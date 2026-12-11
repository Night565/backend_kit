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
	metrics := prommetrics.New()

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, metrics, nil, httpapi.Modules{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "kit_http_requests_total") {
		t.Fatalf("metrics are missing: %s", recorder.Body.String())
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
	metrics := prommetrics.New()
	authHandler := chi.NewRouter()
	authHandler.Get("/me", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, metrics, nil, httpapi.Modules{AuthHandler: authHandler})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	body := recorder.Body.String()
	if !strings.Contains(body, `route="/api/v1/auth/me"`) {
		t.Fatalf("metrics do not contain the full mounted route: %s", body)
	}
	if strings.Contains(body, `route="/me"`) {
		t.Fatalf("metrics contain a truncated route: %s", body)
	}
}
