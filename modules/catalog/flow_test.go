package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/auth"
	authmigrations "github.com/Night565/backend_kit/modules/auth/migrations"
	"github.com/Night565/backend_kit/modules/catalog"
	catalogmigrations "github.com/Night565/backend_kit/modules/catalog/migrations"
)

type allowAll struct{}

func (allowAll) Can(context.Context, auth.Identity, string) (bool, error) {
	return true, nil
}

func (allowAll) Require(string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func TestCatalogFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	adminDB, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	defer func() { _ = adminDB.Close() }()

	schema := "catalog_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = adminDB.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}
	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	defer func() { _ = migrationDB.Close() }()

	runner, err := kitmigrations.NewMulti(migrationDB, []kitmigrations.Source{
		{Name: "auth", FS: authmigrations.FS},
		{Name: "catalog", FS: catalogmigrations.FS},
	}, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		t.Fatalf("create migration runner: %v", err)
	}
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	pool, err := database.Open(ctx, database.Config{DSN: testDSN})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	log := logger.Nop()
	clk := clock.New()
	authModule, err := auth.New(auth.Config{
		DB:           pool,
		Logger:       log,
		Clock:        clk,
		Registration: auth.RegistrationClosed,
		BcryptCost:   10,
		CSRF:         auth.CSRFConfig{Disable: true},
		RateLimit:    auth.RateLimitConfig{Disable: true},
		MaxBodyBytes: 8192,
	})
	if err != nil {
		t.Fatalf("auth.New() error = %v", err)
	}
	if _, err := authModule.CreateUser(ctx, auth.CreateUserInput{
		Email:    "admin@example.com",
		Password: "password123",
		Role:     auth.RoleAdmin,
	}); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	bus := events.NewBus(log)
	slugEvents := make(chan catalog.ProductSlugChangedEvent, 4)
	unsubscribe, err := bus.Subscribe(catalog.EventProductSlugChanged, func(_ context.Context, event events.Event) error {
		if changed, ok := event.(catalog.ProductSlugChangedEvent); ok {
			slugEvents <- changed
		}
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer unsubscribe()

	schemaDefinition := catalog.Schema{
		Options: []catalog.OptionDefinition{
			{
				Key:   "color",
				Title: "Цвет",
				Values: []catalog.OptionValue{
					{Value: "black", Title: "Чёрный"},
					{Value: "white", Title: "Белый"},
				},
			},
		},
		Attributes: []catalog.AttributeDefinition{
			{Key: "material", Title: "Материал", Type: catalog.AttributeString, Required: true},
		},
	}
	catalogModule, err := catalog.New(catalog.Config{
		DB:        pool,
		Logger:    log,
		Clock:     clk,
		Access:    allowAll{},
		Publisher: bus,
		Schema:    schemaDefinition,
		Currency:  "RUB",
		CSRF:      catalog.CSRFConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("catalog.New() error = %v", err)
	}

	router := chi.NewRouter()
	router.Use(authModule.Middleware)
	router.Mount("/api/v1/auth", authModule.Handler())
	router.Mount("/api/v1/catalog", catalogModule.Handler())
	server := httptest.NewServer(router)
	defer server.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	login(t, client, server.URL)

	_, rootID := createCategory(t, client, server.URL, `{"slug":"clothing","title":"Одежда"}`)
	_, childID := createCategory(t, client, server.URL, `{"slug":"tshirts","title":"Футболки","parent_id":"`+rootID+`"}`)

	tree := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/public/categories", "", "", "")
	if tree.StatusCode != http.StatusOK {
		t.Fatalf("public tree status = %d, body = %s", tree.StatusCode, readBody(t, tree))
	}
	var treeBody struct {
		Data struct {
			Categories []struct {
				Slug     string `json:"slug"`
				Children []struct {
					Slug string `json:"slug"`
				} `json:"children"`
			} `json:"categories"`
		} `json:"data"`
	}
	decodeJSON(t, tree, &treeBody)
	_ = tree.Body.Close()
	if len(treeBody.Data.Categories) != 1 || len(treeBody.Data.Categories[0].Children) != 1 {
		t.Fatalf("tree = %+v", treeBody.Data.Categories)
	}

	publicCategory := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/public/categories/clothing", "", "", "")
	if publicCategory.StatusCode != http.StatusOK {
		t.Fatalf("public category status = %d, body = %s", publicCategory.StatusCode, readBody(t, publicCategory))
	}
	_ = publicCategory.Body.Close()

	adminCategories := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/categories", "", "", "")
	if adminCategories.StatusCode != http.StatusOK {
		t.Fatalf("admin categories status = %d, body = %s", adminCategories.StatusCode, readBody(t, adminCategories))
	}
	_ = adminCategories.Body.Close()

	createProductBody := `{
		"slug":"tshirt",
		"title":"Футболка",
		"short_description":"Базовая футболка",
		"description":"Плотный хлопок",
		"attributes":{"material":"хлопок"},
		"category_ids":["` + childID + `"],
		"images":[{"asset_id":"` + uuid.NewString() + `","alt":"Футболка","position":0}],
		"options":[{"key":"color","values":["black","white"]}],
		"variants":[
			{"sku":"TSHIRT-BLK","option_values":{"color":"black"},"price_amount":1000,"available":true},
			{"sku":"TSHIRT-WHT","option_values":{"color":"white"},"price_amount":1200,"available":true}
		]
	}`
	created := request(t, client, http.MethodPost, server.URL+"/api/v1/catalog/products", "", "", createProductBody)
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create product status = %d, body = %s", created.StatusCode, readBody(t, created))
	}
	var createdProduct struct {
		Data struct {
			ID       string `json:"id"`
			Version  int64  `json:"version"`
			Status   string `json:"status"`
			Variants []struct {
				ID  string `json:"id"`
				SKU string `json:"sku"`
			} `json:"variants"`
		} `json:"data"`
	}
	decodeJSON(t, created, &createdProduct)
	productETag := created.Header.Get("ETag")
	_ = created.Body.Close()
	if createdProduct.Data.Status != "draft" || createdProduct.Data.Version != 1 || len(createdProduct.Data.Variants) != 2 {
		t.Fatalf("created product = %+v", createdProduct.Data)
	}
	productID := createdProduct.Data.ID
	var blackVariantID, whiteVariantID string
	for _, variant := range createdProduct.Data.Variants {
		switch variant.SKU {
		case "TSHIRT-BLK":
			blackVariantID = variant.ID
		case "TSHIRT-WHT":
			whiteVariantID = variant.ID
		}
	}
	if blackVariantID == "" || whiteVariantID == "" {
		t.Fatalf("variant ids = black %q, white %q", blackVariantID, whiteVariantID)
	}

	adminProducts := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/products", "", "", "")
	if adminProducts.StatusCode != http.StatusOK {
		t.Fatalf("admin products status = %d, body = %s", adminProducts.StatusCode, readBody(t, adminProducts))
	}
	var adminProductsBody struct {
		Data struct {
			Products []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"products"`
		} `json:"data"`
	}
	decodeJSON(t, adminProducts, &adminProductsBody)
	_ = adminProducts.Body.Close()
	if len(adminProductsBody.Data.Products) != 1 || adminProductsBody.Data.Products[0].ID != productID {
		t.Fatalf("admin products = %+v", adminProductsBody.Data.Products)
	}

	public := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/public/products/tshirt", "", "", "")
	if public.StatusCode != http.StatusNotFound {
		t.Fatalf("draft public status = %d", public.StatusCode)
	}
	_ = public.Body.Close()

	published := request(t, client, http.MethodPost, server.URL+"/api/v1/catalog/products/"+productID+"/publish", "", productETag, "")
	if published.StatusCode != http.StatusOK {
		t.Fatalf("publish status = %d, body = %s", published.StatusCode, readBody(t, published))
	}
	var publishedProduct struct {
		Data struct {
			Status  string `json:"status"`
			Version int64  `json:"version"`
		} `json:"data"`
	}
	decodeJSON(t, published, &publishedProduct)
	productETag = published.Header.Get("ETag")
	_ = published.Body.Close()
	if publishedProduct.Data.Status != "published" || publishedProduct.Data.Version != 2 {
		t.Fatalf("published = %+v", publishedProduct.Data)
	}

	public = request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/public/products/tshirt", "", "", "")
	if public.StatusCode != http.StatusOK {
		t.Fatalf("public product status = %d, body = %s", public.StatusCode, readBody(t, public))
	}
	var publicProduct struct {
		Data struct {
			Slug    string `json:"slug"`
			Options []struct {
				Title string `json:"title"`
			} `json:"options"`
			Variants   []map[string]any `json:"variants"`
			Categories []struct {
				Slug string `json:"slug"`
			} `json:"categories"`
		} `json:"data"`
	}
	decodeJSON(t, public, &publicProduct)
	publicETag := public.Header.Get("ETag")
	_ = public.Body.Close()
	if publicProduct.Data.Slug != "tshirt" || len(publicProduct.Data.Variants) != 2 {
		t.Fatalf("public product = %+v", publicProduct.Data)
	}
	if len(publicProduct.Data.Options) != 1 || publicProduct.Data.Options[0].Title != "Цвет" {
		t.Fatalf("options = %+v", publicProduct.Data.Options)
	}
	if len(publicProduct.Data.Categories) != 1 || publicProduct.Data.Categories[0].Slug != "tshirts" {
		t.Fatalf("categories = %+v", publicProduct.Data.Categories)
	}

	notModified := requestWithIfNoneMatch(t, client, server.URL+"/api/v1/catalog/public/products/tshirt", publicETag)
	if notModified.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional status = %d", notModified.StatusCode)
	}
	_ = notModified.Body.Close()

	for _, query := range []string{
		"?category=clothing",
		"?q=TSHIRT",
		"?min_price=1100&max_price=1300",
		"?available=true",
		"?sort=price_asc",
	} {
		list := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/public/products"+query, "", "", "")
		if list.StatusCode != http.StatusOK {
			t.Fatalf("list %s status = %d, body = %s", query, list.StatusCode, readBody(t, list))
		}
		var listBody struct {
			Data struct {
				Products []map[string]any `json:"products"`
			} `json:"data"`
		}
		decodeJSON(t, list, &listBody)
		_ = list.Body.Close()
		if len(listBody.Data.Products) != 1 {
			t.Fatalf("list %s products = %+v", query, listBody.Data.Products)
		}
	}

	unknownCategory := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/public/products?category=unknown", "", "", "")
	if unknownCategory.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown category status = %d", unknownCategory.StatusCode)
	}
	_ = unknownCategory.Body.Close()

	schemaResponse := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/schema", "", "", "")
	if schemaResponse.StatusCode != http.StatusOK {
		t.Fatalf("schema status = %d, body = %s", schemaResponse.StatusCode, readBody(t, schemaResponse))
	}
	var schemaBody struct {
		Data struct {
			Options    []map[string]any `json:"options"`
			Attributes []map[string]any `json:"attributes"`
		} `json:"data"`
	}
	decodeJSON(t, schemaResponse, &schemaBody)
	_ = schemaResponse.Body.Close()
	if len(schemaBody.Data.Options) != 1 || len(schemaBody.Data.Attributes) != 1 {
		t.Fatalf("schema = %+v", schemaBody.Data)
	}

	missingVariantBody := `{
		"slug":"tshirt",
		"title":"Футболка",
		"attributes":{"material":"хлопок"},
		"category_ids":["` + childID + `"],
		"options":[{"key":"color","values":["black","white"]}],
		"variants":[{"id":"` + blackVariantID + `","sku":"TSHIRT-BLK","option_values":{"color":"black"},"price_amount":1000,"available":true}]
	}`
	missing := request(t, client, http.MethodPut, server.URL+"/api/v1/catalog/products/"+productID, "", productETag, missingVariantBody)
	if missing.StatusCode != http.StatusConflict {
		t.Fatalf("missing variant status = %d, body = %s", missing.StatusCode, readBody(t, missing))
	}
	_ = missing.Body.Close()

	archiveVariantBody := `{
		"slug":"tshirt",
		"title":"Футболка",
		"attributes":{"material":"хлопок"},
		"category_ids":["` + childID + `"],
		"options":[{"key":"color","values":["black","white"]}],
		"variants":[{"id":"` + blackVariantID + `","sku":"TSHIRT-BLK","option_values":{"color":"black"},"price_amount":1000,"available":true}],
		"archive_missing_variants":true
	}`
	archivedVariant := request(t, client, http.MethodPut, server.URL+"/api/v1/catalog/products/"+productID, "", productETag, archiveVariantBody)
	if archivedVariant.StatusCode != http.StatusOK {
		t.Fatalf("archive variant status = %d, body = %s", archivedVariant.StatusCode, readBody(t, archivedVariant))
	}
	var archivedVariantBody struct {
		Data struct {
			PriceFromAmount int64 `json:"price_from_amount"`
			Variants        []struct {
				ID         string  `json:"id"`
				ArchivedAt *string `json:"archived_at"`
			} `json:"variants"`
		} `json:"data"`
	}
	decodeJSON(t, archivedVariant, &archivedVariantBody)
	productETag = archivedVariant.Header.Get("ETag")
	_ = archivedVariant.Body.Close()
	if archivedVariantBody.Data.PriceFromAmount != 1000 || len(archivedVariantBody.Data.Variants) != 2 {
		t.Fatalf("archived variant product = %+v", archivedVariantBody.Data)
	}
	foundArchived := false
	for _, variant := range archivedVariantBody.Data.Variants {
		if variant.ID == whiteVariantID && variant.ArchivedAt != nil {
			foundArchived = true
		}
	}
	if !foundArchived {
		t.Fatalf("white variant must be archived: %+v", archivedVariantBody.Data.Variants)
	}

	restoreVariantBody := `{
		"slug":"tshirt",
		"title":"Футболка",
		"attributes":{"material":"хлопок"},
		"category_ids":["` + childID + `"],
		"options":[{"key":"color","values":["black","white"]}],
		"variants":[
			{"id":"` + blackVariantID + `","sku":"TSHIRT-BLK","option_values":{"color":"black"},"price_amount":1000,"available":true},
			{"id":"` + whiteVariantID + `","sku":"TSHIRT-WHT","option_values":{"color":"white"},"price_amount":1200,"available":true}
		]
	}`
	restored := request(t, client, http.MethodPut, server.URL+"/api/v1/catalog/products/"+productID, "", productETag, restoreVariantBody)
	if restored.StatusCode != http.StatusOK {
		t.Fatalf("restore variant status = %d, body = %s", restored.StatusCode, readBody(t, restored))
	}
	productETag = restored.Header.Get("ETag")
	_ = restored.Body.Close()

	slugBody := `{
		"slug":"tee",
		"title":"Футболка",
		"attributes":{"material":"хлопок"},
		"category_ids":["` + childID + `"],
		"options":[{"key":"color","values":["black","white"]}],
		"variants":[
			{"id":"` + blackVariantID + `","sku":"TSHIRT-BLK","option_values":{"color":"black"},"price_amount":1000,"available":true},
			{"id":"` + whiteVariantID + `","sku":"TSHIRT-WHT","option_values":{"color":"white"},"price_amount":1200,"available":true}
		]
	}`
	updatedSlug := request(t, client, http.MethodPut, server.URL+"/api/v1/catalog/products/"+productID, "", productETag, slugBody)
	if updatedSlug.StatusCode != http.StatusOK {
		t.Fatalf("slug update status = %d, body = %s", updatedSlug.StatusCode, readBody(t, updatedSlug))
	}
	productETag = updatedSlug.Header.Get("ETag")
	_ = updatedSlug.Body.Close()
	select {
	case event := <-slugEvents:
		if event.OldSlug != "tshirt" || event.NewSlug != "tee" {
			t.Fatalf("slug event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("slug change event was not emitted")
	}

	oldPublic := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/public/products/tshirt", "", "", "")
	if oldPublic.StatusCode != http.StatusNotFound {
		t.Fatalf("old slug status = %d", oldPublic.StatusCode)
	}
	_ = oldPublic.Body.Close()

	unpublished := request(t, client, http.MethodPost, server.URL+"/api/v1/catalog/products/"+productID+"/unpublish", "", productETag, "")
	if unpublished.StatusCode != http.StatusOK {
		t.Fatalf("unpublish status = %d, body = %s", unpublished.StatusCode, readBody(t, unpublished))
	}
	productETag = unpublished.Header.Get("ETag")
	_ = unpublished.Body.Close()

	archived := request(t, client, http.MethodDelete, server.URL+"/api/v1/catalog/products/"+productID, "", productETag, "")
	if archived.StatusCode != http.StatusNoContent {
		t.Fatalf("archive status = %d, body = %s", archived.StatusCode, readBody(t, archived))
	}
	_ = archived.Body.Close()

	archivedProduct := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/products/"+productID, "", "", "")
	if archivedProduct.StatusCode != http.StatusOK {
		t.Fatalf("archived get status = %d", archivedProduct.StatusCode)
	}
	archivedETag := archivedProduct.Header.Get("ETag")
	_ = archivedProduct.Body.Close()

	unarchiveProduct := request(t, client, http.MethodPost, server.URL+"/api/v1/catalog/products/"+productID+"/unarchive", "", archivedETag, "")
	if unarchiveProduct.StatusCode != http.StatusOK {
		t.Fatalf("unarchive status = %d, body = %s", unarchiveProduct.StatusCode, readBody(t, unarchiveProduct))
	}
	_ = unarchiveProduct.Body.Close()

	_, secondRootID := createCategory(t, client, server.URL, `{"slug":"accessories","title":"Аксессуары"}`)
	child := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/categories/"+childID, "", "", "")
	if child.StatusCode != http.StatusOK {
		t.Fatalf("get child status = %d", child.StatusCode)
	}
	childETag := child.Header.Get("ETag")
	_ = child.Body.Close()
	moved := request(t, client, http.MethodPut, server.URL+"/api/v1/catalog/categories/"+childID, "", childETag,
		`{"slug":"tshirts","title":"Футболки","parent_id":"`+secondRootID+`"}`)
	if moved.StatusCode != http.StatusOK {
		t.Fatalf("move category status = %d, body = %s", moved.StatusCode, readBody(t, moved))
	}
	_ = moved.Body.Close()

	child = request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/categories/"+childID, "", "", "")
	if child.StatusCode != http.StatusOK {
		t.Fatalf("get moved child status = %d", child.StatusCode)
	}
	childETag = child.Header.Get("ETag")
	_ = child.Body.Close()

	cycle := request(t, client, http.MethodPut, server.URL+"/api/v1/catalog/categories/"+childID, "", childETag,
		`{"slug":"tshirts","title":"Футболки","parent_id":"`+childID+`"}`)
	if cycle.StatusCode != http.StatusPreconditionFailed && cycle.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("cycle status = %d, body = %s", cycle.StatusCode, readBody(t, cycle))
	}
	_ = cycle.Body.Close()

	archiveETag, archiveID := createCategory(t, client, server.URL, `{"slug":"archive-me","title":"Archive me"}`)
	archivedCategory := request(t, client, http.MethodDelete, server.URL+"/api/v1/catalog/categories/"+archiveID, "", archiveETag, "")
	if archivedCategory.StatusCode != http.StatusNoContent {
		t.Fatalf("archive category status = %d, body = %s", archivedCategory.StatusCode, readBody(t, archivedCategory))
	}
	_ = archivedCategory.Body.Close()

	archivedCategoryGet := request(t, client, http.MethodGet, server.URL+"/api/v1/catalog/categories/"+archiveID, "", "", "")
	if archivedCategoryGet.StatusCode != http.StatusOK {
		t.Fatalf("archived category get status = %d", archivedCategoryGet.StatusCode)
	}
	archiveETag = archivedCategoryGet.Header.Get("ETag")
	_ = archivedCategoryGet.Body.Close()

	unarchivedCategory := request(t, client, http.MethodPost, server.URL+"/api/v1/catalog/categories/"+archiveID+"/unarchive", "", archiveETag, "")
	if unarchivedCategory.StatusCode != http.StatusOK {
		t.Fatalf("unarchive category status = %d, body = %s", unarchivedCategory.StatusCode, readBody(t, unarchivedCategory))
	}
	_ = unarchivedCategory.Body.Close()
}

func createCategory(t *testing.T, client *http.Client, baseURL, body string) (string, string) {
	t.Helper()
	response := request(t, client, http.MethodPost, baseURL+"/api/v1/catalog/categories", "", "", body)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create category status = %d, body = %s", response.StatusCode, readBody(t, response))
	}
	var payload struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	decodeJSON(t, response, &payload)
	etag := response.Header.Get("ETag")
	_ = response.Body.Close()
	if payload.Data.ID == "" || etag == "" {
		t.Fatalf("category response = %+v, etag = %q", payload.Data, etag)
	}
	return etag, payload.Data.ID
}

func login(t *testing.T, client *http.Client, baseURL string) {
	t.Helper()
	body := bytes.NewBufferString(`{"email":"admin@example.com","password":"password123"}`)
	request, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/auth/login", body)
	if err != nil {
		t.Fatalf("create login request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("login request: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", response.StatusCode, readBody(t, response))
	}
	_ = response.Body.Close()
}

func request(t *testing.T, client *http.Client, method, target, csrf, ifMatch, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(method, target, strings.NewReader(body))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if ifMatch != "" {
		request.Header.Set("If-Match", ifMatch)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return response
}

func requestWithIfNoneMatch(t *testing.T, client *http.Client, target, etag string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	request.Header.Set("If-None-Match", etag)
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return response
}

func decodeJSON(t *testing.T, response *http.Response, dst any) {
	t.Helper()
	if err := json.NewDecoder(response.Body).Decode(dst); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	defer func() { _ = response.Body.Close() }()
	var buffer bytes.Buffer
	if _, err := buffer.ReadFrom(response.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	return buffer.String()
}
