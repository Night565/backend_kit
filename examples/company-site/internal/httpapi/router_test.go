package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Night565/backend_kit/core/httpx/prommetrics"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/examples/company-site/internal/httpapi"
)

func TestRouterServesPingAndHealth(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.App.Name = "company-site"
	cfg.App.Env = "development"

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil)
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

	if _, err := httpapi.NewRouter(cfg, logger.Nop(), nil, nil); err == nil {
		t.Fatal("expected an error for an empty CORS origin list")
	}
}

func TestRouterServesMetrics(t *testing.T) {
	cfg := &appconfig.Config{}
	metrics := prommetrics.New()

	router, err := httpapi.NewRouter(cfg, logger.Nop(), nil, metrics)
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
