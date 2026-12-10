package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/Night565/backend_kit/core/httpx/prommetrics"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/examples/company-site/internal/httpapi"
)

func TestRouterMatchesSpec(t *testing.T) {
	doc := loadSpec(t)

	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, prommetrics.New(), nil)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	routes, ok := router.(chi.Routes)
	if !ok {
		t.Fatalf("router does not expose chi routes: %T", router)
	}

	err = chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route == "/*" {
			return nil
		}

		pathItem := doc.Paths.Find(route)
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
		if doc.Paths.Find(path) == nil {
			t.Errorf("path %s is not documented", path)
		}
	}
}

func TestOpenAPISpecIsServed(t *testing.T) {
	router, err := httpapi.NewRouter(&appconfig.Config{}, logger.Nop(), nil, nil, nil)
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
