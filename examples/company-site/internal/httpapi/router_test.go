package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Night565/backend_kit/core/httpx/prommetrics"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/examples/company-site/internal/httpapi"
)

func TestRouterServesPingAndHealth(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.App.Name = "company-site"
	cfg.App.Env = "development"

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil, nil, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	cases := []struct {
		method string
		path   string
		want   int
		code   string
	}{
		{http.MethodGet, "/api/v1/ping", http.StatusOK, ""},
		{http.MethodGet, "/health/live", http.StatusOK, ""},
		{http.MethodGet, "/nope", http.StatusNotFound, "not_found"},
		{http.MethodPost, "/api/v1/ping", http.StatusMethodNotAllowed, "method_not_allowed"},
	}
	for _, tc := range cases {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(tc.method, tc.path, nil))
		if recorder.Code != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, recorder.Code, tc.want)
		}
		if tc.code != "" && !strings.Contains(recorder.Body.String(), `"code":"`+tc.code+`"`) {
			t.Errorf("%s %s body = %s", tc.method, tc.path, recorder.Body.String())
		}
	}
}

func TestRouterRejectsInvalidCORS(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.CORS.AllowedOrigins = []string{" "}

	if _, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil, nil, httpapi.Modules{}); err == nil {
		t.Fatal("expected an error for an empty CORS origin list")
	}
}

func TestRouterRejectsInvalidTrustedProxy(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.App.TrustedProxies = []string{"not-a-prefix"}

	if _, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil, nil, httpapi.Modules{}); err == nil {
		t.Fatal("expected an error for an invalid trusted proxy")
	}
}

func TestRouterServesMetrics(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.App.MetricsTokenEnv = "TEST_METRICS_TOKEN"
	t.Setenv("TEST_METRICS_TOKEN", "metrics-secret")
	metrics := prommetrics.New()

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, metrics, nil, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))

	unauthorized := httptest.NewRecorder()
	router.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", unauthorized.Code)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.Header.Set("Authorization", "Bearer metrics-secret")
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "kit_http_requests_total") {
		t.Fatalf("metrics are missing: %s", recorder.Body.String())
	}
}

func TestRouterHidesMetricsWithoutToken(t *testing.T) {
	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, prommetrics.New(), nil, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
}

type denyLimiter struct{}

func (denyLimiter) Allow(context.Context, string) (bool, time.Duration, error) {
	return false, time.Second, nil
}

func TestRouterRateLimitsAPIOnly(t *testing.T) {
	cfg := &appconfig.Config{}

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil, denyLimiter{}, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	apiRecorder := httptest.NewRecorder()
	router.ServeHTTP(apiRecorder, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	if apiRecorder.Code != http.StatusTooManyRequests {
		t.Fatalf("api status = %d", apiRecorder.Code)
	}

	healthRecorder := httptest.NewRecorder()
	router.ServeHTTP(healthRecorder, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if healthRecorder.Code != http.StatusOK {
		t.Fatalf("health status = %d", healthRecorder.Code)
	}
}

func TestRouterReadinessRequiresToken(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.App.ReadinessTokenEnv = "TEST_READINESS_TOKEN"
	t.Setenv("TEST_READINESS_TOKEN", "ready-secret")

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil, nil, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestRouterReadinessHiddenWithoutToken(t *testing.T) {
	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, nil, nil, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestRouterMethodNotAllowedSetsAllow(t *testing.T) {
	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, nil, nil, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/ping", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Allow"); !strings.Contains(got, http.MethodGet) {
		t.Fatalf("Allow = %q", got)
	}
}

func TestRouterCORSAllowsIdempotencyKey(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.CORS.AllowedOrigins = []string{"https://client.example"}
	ordersHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil, nil, httpapi.Modules{OrdersHandler: ordersHandler})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	request := httptest.NewRequest(http.MethodOptions, "/api/v1/orders", nil)
	request.Header.Set("Origin", "https://client.example")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "idempotency-key, x-csrf-token")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
	allow := recorder.Header().Get("Access-Control-Allow-Headers")
	if !strings.Contains(allow, "Idempotency-Key") || !strings.Contains(allow, "X-CSRF-Token") {
		t.Fatalf("allow headers = %q", allow)
	}
	exposed := recorder.Header().Get("Access-Control-Expose-Headers")
	if !strings.Contains(exposed, "Retry-After") || !strings.Contains(exposed, "Idempotent-Replayed") {
		t.Fatalf("expose headers = %q", exposed)
	}
}

func TestRouterRateLimitsMountedModules(t *testing.T) {
	catalogHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, nil, denyLimiter{}, httpapi.Modules{CatalogHandler: catalogHandler})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/catalog/public/products", nil))
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestRouterMountsAuth(t *testing.T) {
	authHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, nil, nil, httpapi.Modules{AuthHandler: authHandler})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestRouterMountsNotifications(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, nil, nil, httpapi.Modules{NotificationsHandler: handler})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/notifications/templates", nil))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestRouterMetricsUseFullMountedRoute(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.App.MetricsTokenEnv = "TEST_METRICS_TOKEN"
	t.Setenv("TEST_METRICS_TOKEN", "metrics-secret")
	metrics := prommetrics.New()
	authHandler := chi.NewRouter()
	authHandler.Get("/me", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, metrics, nil, httpapi.Modules{AuthHandler: authHandler})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.Header.Set("Authorization", "Bearer metrics-secret")
	router.ServeHTTP(recorder, request)

	body := recorder.Body.String()
	if !strings.Contains(body, `route="/api/v1/auth/me"`) {
		t.Fatalf("metrics do not contain the full mounted route: %s", body)
	}
	if strings.Contains(body, `route="/me"`) {
		t.Fatalf("metrics contain a truncated route: %s", body)
	}
}
