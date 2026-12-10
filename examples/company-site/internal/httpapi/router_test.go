package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/httpx/prommetrics"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/examples/company-site/internal/httpapi"
)

func TestRouterServesPingAndHealth(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.App.Name = "company-site"
	cfg.App.Env = "development"

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil, nil)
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

	if _, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil, nil); err == nil {
		t.Fatal("expected an error for an empty CORS origin list")
	}
}

func TestRouterServesMetrics(t *testing.T) {
	cfg := &appconfig.Config{}
	metrics := prommetrics.New()

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, metrics, nil)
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

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil, denyLimiter{})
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
