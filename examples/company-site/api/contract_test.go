package api_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/httpx/prommetrics"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/access"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/cart"
	"github.com/Night565/backend_kit/modules/catalog"
	"github.com/Night565/backend_kit/modules/content"
	"github.com/Night565/backend_kit/modules/forms"
	"github.com/Night565/backend_kit/modules/media"
	"github.com/Night565/backend_kit/modules/notifications"
	"github.com/Night565/backend_kit/modules/orders"
	"github.com/Night565/backend_kit/modules/seo"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/examples/company-site/internal/httpapi"
)

func TestRouterMatchesSpec(t *testing.T) {
	doc := loadSpec(t)

	cfg := &appconfig.Config{}
	cfg.App.MetricsTokenEnv = "CONTRACT_METRICS_TOKEN"
	t.Setenv("CONTRACT_METRICS_TOKEN", "contract-secret")

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, prommetrics.New(), nil, testModules(t))
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	routes, ok := router.(chi.Routes)
	if !ok {
		t.Fatalf("router does not expose chi routes: %T", router)
	}

	implemented := make(map[string]map[string]struct{})
	err = chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route == "/*" {
			return nil
		}
		normalized := normalizeRoute(route)
		if implemented[normalized] == nil {
			implemented[normalized] = make(map[string]struct{})
		}
		implemented[normalized][strings.ToUpper(method)] = struct{}{}

		pathItem := doc.Paths.Find(route)
		if pathItem == nil && strings.HasSuffix(route, "/") && route != "/" {
			pathItem = doc.Paths.Find(strings.TrimSuffix(route, "/"))
		}
		if pathItem == nil {
			t.Errorf("route %s %s is not documented", method, route)
			return nil
		}
		if pathItem.GetOperation(method) == nil {
			t.Errorf("operation %s %s is not documented", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk routes: %v", err)
	}

	for _, path := range []string{"/health/live", "/health/ready"} {
		normalized := normalizeRoute(path)
		if implemented[normalized] == nil {
			implemented[normalized] = make(map[string]struct{})
		}
		implemented[normalized][http.MethodGet] = struct{}{}
	}

	for path, pathItem := range doc.Paths.Map() {
		normalized := normalizeRoute(path)
		for method := range pathItem.Operations() {
			if _, ok := implemented[normalized][strings.ToUpper(method)]; !ok {
				t.Errorf("documented operation %s %s is not implemented", method, path)
			}
		}
	}

	csrfRecorder := httptest.NewRecorder()
	router.ServeHTTP(csrfRecorder, httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil))
	if csrfRecorder.Code != http.StatusNoContent {
		t.Errorf("auth mount status = %d, want 204", csrfRecorder.Code)
	}

	for _, path := range []string{"/health/live", "/health/ready"} {
		if doc.Paths.Find(path) == nil {
			t.Errorf("path %s is not documented", path)
		}
	}
}

func normalizeRoute(path string) string {
	if len(path) > 1 {
		path = strings.TrimSuffix(path, "/")
	}
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			parts[i] = "{}"
		}
	}
	return strings.Join(parts, "/")
}

func TestResponsesMatchSpec(t *testing.T) {
	doc := loadSpec(t)
	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, nil, nil, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("ping status = %d", recorder.Code)
	}
	validateResponse(t, doc, http.MethodGet, "/api/v1/ping", recorder)

	notFound := httptest.NewRecorder()
	router.ServeHTTP(notFound, httptest.NewRequest(http.MethodGet, "/api/v1/ping/missing", nil))
	if notFound.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d", notFound.Code)
	}
	if !strings.Contains(notFound.Body.String(), `"code":"not_found"`) {
		t.Fatalf("unexpected 404 body: %s", notFound.Body.String())
	}
}

func validateResponse(t *testing.T, doc *openapi3.T, method, path string, recorder *httptest.ResponseRecorder) {
	t.Helper()
	pathItem := doc.Paths.Find(path)
	if pathItem == nil {
		t.Fatalf("path %s is not documented", path)
	}
	operation := pathItem.GetOperation(method)
	if operation == nil {
		t.Fatalf("operation %s %s is not documented", method, path)
	}

	request := httptest.NewRequest(method, path, nil)
	err := openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request: request,
			Route: &routers.Route{
				Spec:      doc,
				Path:      path,
				PathItem:  pathItem,
				Method:    method,
				Operation: operation,
			},
		},
		Status:  recorder.Code,
		Header:  recorder.Header(),
		Body:    io.NopCloser(bytes.NewReader(recorder.Body.Bytes())),
		Options: &openapi3filter.Options{IncludeResponseStatus: true},
	})
	if err != nil {
		t.Fatalf("response %s %s does not match spec: %v", method, path, err)
	}
}

func testModules(t *testing.T) httpapi.Modules {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), "postgres://user:pass@127.0.0.1:1/db?sslmode=disable")
	if err != nil {
		t.Fatalf("create lazy pool: %v", err)
	}
	t.Cleanup(pool.Close)

	authModule, err := auth.New(auth.Config{
		DB:           pool,
		Logger:       logger.Nop(),
		BcryptCost:   10,
		CSRF:         auth.CSRFConfig{Disable: true},
		RateLimit:    auth.RateLimitConfig{Disable: true},
		MaxBodyBytes: 8192,
		PasswordReset: auth.PasswordResetConfig{
			Enabled:  true,
			Notifier: contractNotifier{},
		},
	})
	if err != nil {
		t.Fatalf("auth.New: %v", err)
	}

	accessModule, err := access.New(access.Config{
		DB:     pool,
		Logger: logger.Nop(),
		CSRF:   access.CSRFConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}

	mediaModule, err := media.New(media.Config{
		DB:         pool,
		Logger:     logger.Nop(),
		Access:     accessModule,
		StorageDir: t.TempDir(),
		CSRF:       media.CSRFConfig{Disable: true},
		RateLimit:  media.RateLimitConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("media.New: %v", err)
	}

	formsModule, err := forms.New(forms.Config{
		DB:        pool,
		Logger:    logger.Nop(),
		Access:    accessModule,
		CSRF:      forms.CSRFConfig{Disable: true},
		RateLimit: forms.RateLimitConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("forms.New: %v", err)
	}

	contentModule, err := content.New(content.Config{
		DB:     pool,
		Logger: logger.Nop(),
		Access: accessModule,
		CSRF:   content.CSRFConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("content.New: %v", err)
	}

	catalogModule, err := catalog.New(catalog.Config{
		DB:       pool,
		Logger:   logger.Nop(),
		Access:   accessModule,
		Currency: "RUB",
		CSRF:     catalog.CSRFConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("catalog.New: %v", err)
	}

	cartModule, err := cart.New(cart.Config{
		DB:       pool,
		Logger:   logger.Nop(),
		Catalog:  contractCartCatalog{module: catalogModule},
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

	ordersModule, err := orders.New(orders.Config{
		DB:               pool,
		Logger:           logger.Nop(),
		Access:           accessModule,
		Cart:             contractOrdersCart{},
		Catalog:          contractOrdersCatalog{},
		GuestToken:       func(*http.Request) string { return "" },
		IdempotencyStore: httpx.NewMemoryIdempotencyStore(),
		CSRF:             orders.CSRFConfig{Disable: true},
		RateLimit:        orders.RateLimitConfig{Disable: true},
		Currency:         "RUB",
	})
	if err != nil {
		t.Fatalf("orders.New: %v", err)
	}

	notificationsModule, err := notifications.New(notifications.Config{
		DB:     pool,
		Logger: logger.Nop(),
		Access: accessModule,
		Sender: contractSender{},
		From:   "no-reply@example.com",
		Worker: notifications.WorkerConfig{Disable: true},
		CSRF:   notifications.CSRFConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("notifications.New: %v", err)
	}

	seoModule, err := seo.New(seo.Config{
		DB:           pool,
		Logger:       logger.Nop(),
		Access:       accessModule,
		SiteURL:      "https://example.com",
		CSRF:         seo.CSRFConfig{Disable: true},
		MaxBodyBytes: 65536,
		Robots:       seo.RobotsConfig{DisallowAll: true},
	})
	if err != nil {
		t.Fatalf("seo.New: %v", err)
	}

	return httpapi.Modules{
		AuthHandler:           authModule.Handler(),
		AuthMiddleware:        authModule.Middleware,
		AccessHandler:         accessModule.Handler(),
		MediaHandler:          mediaModule.Handler(),
		FormsHandler:          formsModule.Handler(),
		ContentHandler:        contentModule.Handler(),
		CatalogHandler:        catalogModule.Handler(),
		CartHandler:           cartModule.Handler(),
		OrdersHandler:         ordersModule.Handler(),
		SEOHandler:            seoModule.Handler(),
		SEOSitemapHandler:     seoModule.SitemapHandler(),
		SEORobotsHandler:      seoModule.RobotsHandler(),
		SEORedirectMiddleware: seoModule.RedirectMiddleware,
		NotificationsHandler:  notificationsModule.Handler(),
	}
}

type contractSender struct{}

func (contractSender) Send(context.Context, notifications.Message) error { return nil }

type contractNotifier struct{}

func (contractNotifier) PasswordResetRequested(context.Context, auth.PasswordResetEvent) error {
	return nil
}

type contractCartCatalog struct {
	module *catalog.Module
}

func (c contractCartCatalog) Variants(ctx context.Context, ids []uuid.UUID) ([]cart.Variant, error) {
	variants, err := c.module.Variants(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make([]cart.Variant, 0, len(variants))
	for _, variant := range variants {
		result = append(result, cart.Variant{
			ID:              variant.ID,
			ProductID:       variant.ProductID,
			ProductSlug:     variant.ProductSlug,
			ProductTitle:    variant.ProductTitle,
			VariantTitle:    variant.Title,
			SKU:             variant.SKU,
			PriceAmount:     variant.PriceAmount,
			CompareAtAmount: variant.CompareAtAmount,
			Currency:        variant.Currency,
			Available:       variant.Available,
			CoverAssetID:    variant.CoverAssetID,
		})
	}
	return result, nil
}

type contractOrdersCart struct{}

func (contractOrdersCart) CheckoutSnapshot(context.Context, orders.CartIdentity) (orders.CartSnapshot, error) {
	return orders.CartSnapshot{}, nil
}

func (contractOrdersCart) Checkout(context.Context, database.DBTX, orders.CartIdentity, int64) (orders.CartCheckout, error) {
	return orders.CartCheckout{}, nil
}

type contractOrdersCatalog struct{}

func (contractOrdersCatalog) Variants(context.Context, []uuid.UUID) ([]orders.Variant, error) {
	return nil, nil
}

func TestOpenAPISpecIsServed(t *testing.T) {
	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, nil, nil, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Header().Get("Content-Type"), "application/yaml") {
		t.Fatalf("content type = %q", recorder.Header().Get("Content-Type"))
	}
	if !strings.Contains(recorder.Body.String(), "openapi: 3.0.3") {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}
