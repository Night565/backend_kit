package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/httpx"
)

func corsHandler(t *testing.T, cfg httpx.CORSConfig) http.Handler {
	t.Helper()
	middleware, err := httpx.CORS(cfg)
	if err != nil {
		t.Fatalf("CORS: %v", err)
	}
	return middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
}

func TestCORSAllowsExactOrigin(t *testing.T) {
	handler := corsHandler(t, httpx.CORSConfig{
		AllowedOrigins:   []string{"https://client.example"},
		AllowCredentials: true,
		MaxAge:           time.Hour,
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://client.example")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "https://client.example" {
		t.Fatalf("allow origin = %q", got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("allow credentials = %q", got)
	}
	if recorder.Header().Get("Vary") != "Origin" {
		t.Fatalf("Vary = %q", recorder.Header().Get("Vary"))
	}
}

func TestCORSRejectsUnknownOriginWithoutHeaders(t *testing.T) {
	handler := corsHandler(t, httpx.CORSConfig{AllowedOrigins: []string{"https://client.example"}})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://evil.example")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unexpected allow origin %q", got)
	}
	if got := recorder.Header().Get("Vary"); got != "Origin" {
		t.Fatalf("Vary = %q, want Origin", got)
	}
	if recorder.Body.String() != "ok" {
		t.Fatalf("request was not forwarded: %q", recorder.Body.String())
	}
}

func TestCORSPreflight(t *testing.T) {
	handler := corsHandler(t, httpx.CORSConfig{
		AllowedOrigins: []string{"https://client.example"},
		AllowedHeaders: []string{"Content-Type", "Authorization"},
		MaxAge:         10 * time.Minute,
	})

	request := httptest.NewRequest(http.MethodOptions, "/api/v1/items", nil)
	request.Header.Set("Origin", "https://client.example")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Methods"); got == "" {
		t.Fatal("allow methods header missing")
	}
	if got := recorder.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type, Authorization" {
		t.Fatalf("allow headers = %q", got)
	}
	if got := recorder.Header().Get("Access-Control-Max-Age"); got != "600" {
		t.Fatalf("max age = %q", got)
	}
}

func TestCORSWithoutOriginPassesThrough(t *testing.T) {
	handler := corsHandler(t, httpx.CORSConfig{AllowedOrigins: []string{"https://client.example"}})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK || recorder.Body.String() != "ok" {
		t.Fatalf("request was not forwarded: %d %q", recorder.Code, recorder.Body.String())
	}
}

func TestCORSValidation(t *testing.T) {
	if _, err := httpx.CORS(httpx.CORSConfig{AllowedOrigins: []string{"*"}, AllowCredentials: true}); err == nil {
		t.Fatal("expected wildcard+credentials error")
	}
	if _, err := httpx.CORS(httpx.CORSConfig{}); err == nil {
		t.Fatal("expected missing origins error")
	}
}
