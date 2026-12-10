package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
)

func csrfHandler(t *testing.T, cfg httpx.CSRFConfig) http.Handler {
	t.Helper()
	middleware, err := httpx.CSRF(cfg)
	if err != nil {
		t.Fatalf("CSRF: %v", err)
	}
	return middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func csrfTokenFromResponse(t *testing.T, recorder *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "csrf_token" {
			return cookie
		}
	}
	t.Fatal("csrf cookie is missing")
	return nil
}

func TestCSRFSetsTokenOnSafeRequest(t *testing.T) {
	handler := csrfHandler(t, httpx.CSRFConfig{})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	cookie := csrfTokenFromResponse(t, recorder)
	if len(cookie.Value) == 0 {
		t.Fatal("empty csrf token")
	}
	if cookie.HttpOnly {
		t.Fatal("csrf cookie must be readable by the frontend")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("same site = %v", cookie.SameSite)
	}
}

func TestCSRFRejectsUnsafeRequestWithoutToken(t *testing.T) {
	handler := csrfHandler(t, httpx.CSRFConfig{})
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"forbidden"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestCSRFRejectsMismatchedToken(t *testing.T) {
	handler := csrfHandler(t, httpx.CSRFConfig{})

	getRecorder := httptest.NewRecorder()
	handler.ServeHTTP(getRecorder, httptest.NewRequest(http.MethodGet, "/", nil))
	cookie := csrfTokenFromResponse(t, getRecorder)

	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.AddCookie(cookie)
	request.Header.Set("X-CSRF-Token", "wrong-token")
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestCSRFAcceptsMatchingToken(t *testing.T) {
	handler := csrfHandler(t, httpx.CSRFConfig{})

	getRecorder := httptest.NewRecorder()
	handler.ServeHTTP(getRecorder, httptest.NewRequest(http.MethodGet, "/", nil))
	cookie := csrfTokenFromResponse(t, getRecorder)

	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.AddCookie(cookie)
	request.Header.Set("X-CSRF-Token", cookie.Value)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestCSRFSkipsConfiguredRequests(t *testing.T) {
	handler := csrfHandler(t, httpx.CSRFConfig{
		Skip: func(r *http.Request) bool {
			return strings.HasPrefix(r.URL.Path, "/webhooks/")
		},
	})

	request := httptest.NewRequest(http.MethodPost, "/webhooks/payment", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestCSRFRejectsInvalidCookieToken(t *testing.T) {
	handler := csrfHandler(t, httpx.CSRFConfig{})

	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.AddCookie(&http.Cookie{Name: "csrf_token", Value: "short"})
	request.Header.Set("X-CSRF-Token", "short")
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d", recorder.Code)
	}
}
