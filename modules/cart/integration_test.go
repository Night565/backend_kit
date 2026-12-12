package cart_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/cart"
	"github.com/Night565/backend_kit/modules/cart/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/cart/internal/application"
	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

type fakeCatalog struct {
	variants map[uuid.UUID]cart.Variant
}

func (f *fakeCatalog) Variants(_ context.Context, ids []uuid.UUID) ([]cart.Variant, error) {
	result := make([]cart.Variant, 0, len(ids))
	for _, id := range ids {
		if variant, ok := f.variants[id]; ok {
			result = append(result, variant)
		}
	}
	return result, nil
}

type fakePortsCatalog struct {
	variants map[uuid.UUID]ports.Variant
}

func (f *fakePortsCatalog) Variants(_ context.Context, ids []uuid.UUID) ([]ports.Variant, error) {
	result := make([]ports.Variant, 0, len(ids))
	for _, id := range ids {
		if variant, ok := f.variants[id]; ok {
			result = append(result, variant)
		}
	}
	return result, nil
}

func setupCartDB(t *testing.T) (*pgxpool.Pool, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	adminDB, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })

	schema := "cart_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	})

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}
	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	t.Cleanup(func() { _ = migrationDB.Close() })

	runner, err := kitmigrations.NewMulti(migrationDB, []kitmigrations.Source{
		{Name: "cart", FS: cart.Migrations()},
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
	t.Cleanup(pool.Close)
	return pool, migrationDB
}

func dsnWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("search_path", schema+",public")
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

type httpResult struct {
	Status  int
	Header  http.Header
	Cookies []*http.Cookie
	Payload map[string]any
}

func doRequest(t *testing.T, client *http.Client, method, target, body string, headers map[string]string) httpResult {
	t.Helper()
	request, err := http.NewRequest(method, target, bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	defer func() { _ = response.Body.Close() }()

	var payload map[string]any
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil && response.StatusCode != http.StatusNoContent {
		t.Fatalf("decode %s %s: %v", method, target, err)
	}
	return httpResult{
		Status:  response.StatusCode,
		Header:  response.Header,
		Cookies: response.Cookies(),
		Payload: payload,
	}
}

func dataObject(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	data, ok := payload["data"].(map[string]any)
	if !ok {
		t.Fatalf("payload = %+v, want data object", payload)
	}
	return data
}

func TestCartHTTPFlow(t *testing.T) {
	pool, db := setupCartDB(t)
	variantID := uuid.New()
	productID := uuid.New()
	catalog := &fakeCatalog{variants: map[uuid.UUID]cart.Variant{
		variantID: {
			ID:           variantID,
			ProductID:    productID,
			ProductSlug:  "tshirt",
			ProductTitle: "T-Shirt",
			VariantTitle: "Black",
			SKU:          "TSHIRT-BLK",
			PriceAmount:  1000,
			Currency:     "RUB",
			Available:    true,
		},
	}}

	module, err := cart.New(cart.Config{
		DB:       pool,
		Logger:   logger.Nop(),
		Catalog:  catalog,
		Currency: "RUB",
		CSRF:     cart.CSRFConfig{Disable: true},
		Cookie:   cart.CookieConfig{MaxAge: time.Hour},
		RateLimit: cart.RateLimitConfig{
			Disable: true,
		},
	})
	if err != nil {
		t.Fatalf("cart.New: %v", err)
	}

	server := httptest.NewServer(module.Handler())
	defer server.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	base := server.URL

	result := doRequest(t, client, http.MethodGet, base+"/", "", nil)
	if result.Status != http.StatusOK {
		t.Fatalf("GET status = %d", result.Status)
	}
	if data := dataObject(t, result.Payload); len(data["items"].([]any)) != 0 {
		t.Fatal("empty cart has items")
	}
	if len(result.Cookies) != 0 {
		t.Fatal("empty GET set cookies")
	}

	body := `{"variant_id":"` + variantID.String() + `","quantity":2}`
	result = doRequest(t, client, http.MethodPost, base+"/items", body, nil)
	if result.Status != http.StatusOK {
		t.Fatalf("POST status = %d: %+v", result.Status, result.Payload)
	}
	data := dataObject(t, result.Payload)
	if data["total_quantity"].(float64) != 2 || data["subtotal_amount"].(float64) != 2000 {
		t.Fatalf("cart = %+v", data)
	}
	etag := result.Header.Get("ETag")
	if etag == "" {
		t.Fatal("ETag is missing")
	}

	serverURL, _ := url.Parse(base)
	cookies := jar.Cookies(serverURL)
	var token string
	for _, cookie := range cookies {
		if cookie.Name == "cart_token" {
			token = cookie.Value
		}
	}
	if token == "" {
		t.Fatal("cart cookie is missing")
	}
	var hash []byte
	if err := db.QueryRow(`SELECT guest_token_hash FROM cart_carts`).Scan(&hash); err != nil {
		t.Fatalf("select guest token hash: %v", err)
	}
	if len(hash) != 32 {
		t.Fatalf("guest token hash length = %d, want 32", len(hash))
	}
	if string(hash) == token {
		t.Fatal("raw guest token is stored in the database")
	}

	catalog.variants[variantID] = cart.Variant{
		ID:           variantID,
		ProductID:    productID,
		ProductSlug:  "tshirt",
		ProductTitle: "T-Shirt",
		VariantTitle: "Black",
		SKU:          "TSHIRT-BLK",
		PriceAmount:  1200,
		Currency:     "RUB",
		Available:    true,
	}

	result = doRequest(t, client, http.MethodGet, base+"/", "", nil)
	data = dataObject(t, result.Payload)
	item := data["items"].([]any)[0].(map[string]any)
	if item["price_changed"] != true || item["unit_price_amount"].(float64) != 1200 {
		t.Fatalf("item = %+v", item)
	}
	if data["subtotal_amount"].(float64) != 2400 {
		t.Fatalf("subtotal = %v", data["subtotal_amount"])
	}

	itemID := item["id"].(string)
	result = doRequest(t, client, http.MethodPatch, base+"/items/"+itemID,
		`{"quantity":3}`, map[string]string{"If-Match": `"999"`})
	if result.Status != http.StatusPreconditionFailed {
		t.Fatalf("stale PATCH status = %d, want 412", result.Status)
	}

	result = doRequest(t, client, http.MethodGet, base+"/", "", nil)
	currentETag := result.Header.Get("ETag")
	result = doRequest(t, client, http.MethodPatch, base+"/items/"+itemID,
		`{"quantity":3}`, map[string]string{"If-Match": currentETag})
	if result.Status != http.StatusOK {
		t.Fatalf("PATCH status = %d: %+v", result.Status, result.Payload)
	}
	if data := dataObject(t, result.Payload); data["total_quantity"].(float64) != 3 {
		t.Fatalf("total quantity = %v", data["total_quantity"])
	}

	result = doRequest(t, client, http.MethodDelete, base+"/items/"+itemID, "", nil)
	if result.Status != http.StatusOK {
		t.Fatalf("DELETE item status = %d", result.Status)
	}

	result = doRequest(t, client, http.MethodDelete, base+"/", "", nil)
	if result.Status != http.StatusNoContent {
		t.Fatalf("DELETE cart status = %d", result.Status)
	}
}

func TestCartSQLConstraints(t *testing.T) {
	_, db := setupCartDB(t)
	now := time.Now().UTC()
	userID := uuid.New()
	hash := bytes.Repeat([]byte{1}, 32)

	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, user_id, currency, version, created_at, updated_at)
		VALUES ($1, $2, 'RUB', 1, $3, $3)`, uuid.New(), userID, now); err != nil {
		t.Fatalf("insert user cart: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, user_id, currency, version, created_at, updated_at)
		VALUES ($1, $2, 'RUB', 1, $3, $3)`, uuid.New(), userID, now); database.SQLState(err) != "23505" {
		t.Fatalf("duplicate user cart error = %v, want unique violation", err)
	}

	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, guest_token_hash, currency, version, created_at, updated_at, expires_at)
		VALUES ($1, $2, 'RUB', 1, $3, $3, $4)`, uuid.New(), hash, now, now.Add(time.Hour)); err != nil {
		t.Fatalf("insert guest cart: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, guest_token_hash, currency, version, created_at, updated_at)
		VALUES ($1, $2, 'RUB', 1, $3, $3)`, uuid.New(), hash, now); database.SQLState(err) != "23505" {
		t.Fatalf("duplicate guest cart error = %v, want unique violation", err)
	}

	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, currency, version, created_at, updated_at)
		VALUES ($1, 'RUB', 1, $2, $2)`, uuid.New(), now); database.SQLState(err) != "23514" {
		t.Fatalf("ownerless cart error = %v, want check violation", err)
	}
	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, user_id, guest_token_hash, currency, version, created_at, updated_at)
		VALUES ($1, $2, $3, 'RUB', 1, $4, $4)`, uuid.New(), uuid.New(), hash, now); database.SQLState(err) != "23514" {
		t.Fatalf("double-owned cart error = %v, want check violation", err)
	}
	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, guest_token_hash, currency, version, created_at, updated_at)
		VALUES ($1, $2, 'RUB', 1, $3, $3)`, uuid.New(), []byte{1, 2}, now); database.SQLState(err) != "23514" {
		t.Fatalf("short guest hash error = %v, want check violation", err)
	}

	var cartID uuid.UUID
	if err := db.QueryRow(`SELECT id FROM cart_carts WHERE user_id = $1`, userID).Scan(&cartID); err != nil {
		t.Fatalf("select user cart: %v", err)
	}
	variantID := uuid.New()
	if _, err := db.Exec(`
		INSERT INTO cart_items (
			id, cart_id, variant_id, product_id, product_slug, product_title,
			variant_title, sku, quantity, added_unit_price_amount, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, 'tshirt', 'T-Shirt', 'Black', 'TSHIRT', 1, 100, $5, $5)`,
		uuid.New(), cartID, variantID, uuid.New(), now); err != nil {
		t.Fatalf("insert item: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO cart_items (
			id, cart_id, variant_id, product_id, product_slug, product_title,
			variant_title, sku, quantity, added_unit_price_amount, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, 'tshirt', 'T-Shirt', 'Black', 'TSHIRT', 1, 100, $5, $5)`,
		uuid.New(), cartID, variantID, uuid.New(), now); database.SQLState(err) != "23505" {
		t.Fatalf("duplicate item error = %v, want unique violation", err)
	}
	if _, err := db.Exec(`
		INSERT INTO cart_items (
			id, cart_id, variant_id, product_id, product_slug, product_title,
			variant_title, sku, quantity, added_unit_price_amount, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, 'tshirt', 'T-Shirt', 'Black', 'TSHIRT', 0, 100, $5, $5)`,
		uuid.New(), cartID, uuid.New(), uuid.New(), now); database.SQLState(err) != "23514" {
		t.Fatalf("zero quantity error = %v, want check violation", err)
	}

	if _, err := db.Exec(`DELETE FROM cart_carts WHERE id = $1`, cartID); err != nil {
		t.Fatalf("delete cart: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM cart_items WHERE cart_id = $1`, cartID).Scan(&count); err != nil {
		t.Fatalf("count items: %v", err)
	}
	if count != 0 {
		t.Fatalf("items after cascade = %d, want 0", count)
	}
}

func TestCartMergeWithRealStore(t *testing.T) {
	pool, db := setupCartDB(t)
	guestVariantID := uuid.New()
	userVariantID := uuid.New()
	catalog := &fakePortsCatalog{variants: map[uuid.UUID]ports.Variant{
		guestVariantID: {
			ID: guestVariantID, ProductID: uuid.New(), ProductSlug: "guest", ProductTitle: "Guest",
			VariantTitle: "One", SKU: "GUEST-1", PriceAmount: 100, Currency: "RUB", Available: true,
		},
		userVariantID: {
			ID: userVariantID, ProductID: uuid.New(), ProductSlug: "user", ProductTitle: "User",
			VariantTitle: "Two", SKU: "USER-1", PriceAmount: 200, Currency: "RUB", Available: true,
		},
	}}
	store, err := postgres.NewStore(pool)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	fakeClock := clock.NewFake(time.Now().UTC())
	service, err := application.New(application.Config{
		Store:          store,
		Clock:          fakeClock,
		Logger:         logger.Nop(),
		Catalog:        catalog,
		Currency:       "RUB",
		Limits:         domain.Limits{MaxItems: 10, MaxQuantityPerLine: 99},
		GuestRetention: time.Hour,
	})
	if err != nil {
		t.Fatalf("application.New: %v", err)
	}

	ctx := context.Background()
	guest, err := service.Add(ctx, application.AddInput{VariantID: guestVariantID, Quantity: 1})
	if err != nil {
		t.Fatalf("guest Add: %v", err)
	}
	userID := uuid.New()
	if _, err := service.Add(ctx, application.AddInput{
		Identity:  application.Identity{UserID: userID},
		VariantID: userVariantID,
		Quantity:  2,
	}); err != nil {
		t.Fatalf("user Add: %v", err)
	}

	merged, err := service.Get(ctx, application.Identity{UserID: userID, GuestToken: guest.GuestToken})
	if err != nil {
		t.Fatalf("Get merge: %v", err)
	}
	if !merged.ClearGuestToken || merged.Cart.ItemCount != 2 || merged.Cart.TotalQuantity != 3 {
		t.Fatalf("merged cart = %+v", merged.Cart)
	}
	var carts int
	if err := db.QueryRow(`SELECT COUNT(*) FROM cart_carts`).Scan(&carts); err != nil {
		t.Fatalf("count carts: %v", err)
	}
	if carts != 1 {
		t.Fatalf("carts = %d, want 1", carts)
	}

	claimGuest, err := service.Add(ctx, application.AddInput{VariantID: guestVariantID, Quantity: 1})
	if err != nil {
		t.Fatalf("claim guest Add: %v", err)
	}
	secondUserID := uuid.New()
	claimed, err := service.Get(ctx, application.Identity{UserID: secondUserID, GuestToken: claimGuest.GuestToken})
	if err != nil {
		t.Fatalf("Get claim: %v", err)
	}
	if claimed.Cart.ID == nil || *claimed.Cart.ID != *claimGuest.Cart.ID {
		t.Fatal("guest cart was not claimed")
	}
}

func TestCartCleanup(t *testing.T) {
	pool, db := setupCartDB(t)
	now := time.Now().UTC()
	expiredID := uuid.New()
	emptyID := uuid.New()
	activeID := uuid.New()

	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, guest_token_hash, currency, version, created_at, updated_at, expires_at)
		VALUES ($1, $2, 'RUB', 1, $3, $3, $4)`,
		expiredID, bytes.Repeat([]byte{2}, 32), now.Add(-48*time.Hour), now.Add(-24*time.Hour)); err != nil {
		t.Fatalf("insert expired cart: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, user_id, currency, version, created_at, updated_at)
		VALUES ($1, $2, 'RUB', 1, $3, $3)`,
		emptyID, uuid.New(), now.Add(-48*time.Hour)); err != nil {
		t.Fatalf("insert empty cart: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO cart_carts (id, user_id, currency, version, created_at, updated_at)
		VALUES ($1, $2, 'RUB', 1, $3, $3)`,
		activeID, uuid.New(), now.Add(-48*time.Hour)); err != nil {
		t.Fatalf("insert active cart: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO cart_items (
			id, cart_id, variant_id, product_id, product_slug, product_title,
			variant_title, sku, quantity, added_unit_price_amount, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, 'product', 'Product', 'Variant', 'SKU-1', 1, 100, $5, $5)`,
		uuid.New(), activeID, uuid.New(), uuid.New(), now); err != nil {
		t.Fatalf("insert active item: %v", err)
	}

	result, err := cart.Cleanup(context.Background(), cart.CleanupConfig{
		DB:             pool,
		Logger:         logger.Nop(),
		Clock:          clock.NewFake(now),
		EmptyRetention: 24 * time.Hour,
	}, cart.CleanupOptions{Batch: 10})
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if result.Carts != 2 {
		t.Fatalf("removed carts = %d, want 2", result.Carts)
	}
	var remaining uuid.UUID
	if err := db.QueryRow(`SELECT id FROM cart_carts`).Scan(&remaining); err != nil {
		t.Fatalf("select remaining cart: %v", err)
	}
	if remaining != activeID {
		t.Fatalf("remaining cart = %s, want %s", remaining, activeID)
	}
}
