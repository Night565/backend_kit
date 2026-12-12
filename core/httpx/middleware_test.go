package httpx_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
)

func testLogger(t *testing.T) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	log, err := logger.NewWithWriter(logger.Config{Level: "debug", Format: "json"}, buf)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	return log, buf
}

func TestRequestIDPreservesValidClientID(t *testing.T) {
	log := logger.Nop()
	var seen string
	handler := httpx.RequestID(log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = logger.RequestID(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(httpx.RequestIDHeader, "client.req-1")
	handler.ServeHTTP(recorder, request)

	if seen != "client.req-1" {
		t.Fatalf("context request id = %q", seen)
	}
	if got := recorder.Header().Get(httpx.RequestIDHeader); got != "client.req-1" {
		t.Fatalf("response header = %q", got)
	}
}

func TestRequestIDRejectsUnsafeClientID(t *testing.T) {
	var seen string
	handler := httpx.RequestID(logger.Nop())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = logger.RequestID(r.Context())
	}))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(httpx.RequestIDHeader, "bad id with spaces and <script>")
	handler.ServeHTTP(recorder, request)

	if seen == "" || seen == "bad id with spaces and <script>" {
		t.Fatalf("unsafe request id was preserved: %q", seen)
	}
	if got := recorder.Header().Get(httpx.RequestIDHeader); got != seen {
		t.Fatalf("response header %q does not match context %q", got, seen)
	}
}

func TestRecoverWritesInternalError(t *testing.T) {
	log, logs := testLogger(t)
	handler := httpx.Chain(
		httpx.RequestID(log),
		httpx.Recover(log),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom with secret=abc")
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	if strings.Contains(body, "secret=abc") || strings.Contains(body, "goroutine") {
		t.Fatalf("panic details leaked: %s", body)
	}
	if !strings.Contains(body, `"code":"internal_error"`) {
		t.Fatalf("unexpected body: %s", body)
	}
	if !strings.Contains(logs.String(), "panic recovered") {
		t.Fatalf("panic was not logged: %s", logs.String())
	}
}

func TestRecoverDoesNotRewriteStartedResponse(t *testing.T) {
	handler := httpx.Chain(
		httpx.RequestID(logger.Nop()),
		httpx.Recover(logger.Nop()),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("partial"))
		panic("late panic")
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", recorder.Code)
	}
	if recorder.Body.String() != "partial" {
		t.Fatalf("body = %q", recorder.Body.String())
	}
}

func TestAccessLog(t *testing.T) {
	log, logs := testLogger(t)
	handler := httpx.Chain(
		httpx.RequestID(log),
		httpx.AccessLog(log),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/items?token=super-secret", nil)
	request.RemoteAddr = "192.0.2.10:12345"
	handler.ServeHTTP(recorder, request)

	var record map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &record); err != nil {
		t.Fatalf("decode log: %v\n%s", err, logs.String())
	}
	if record["method"] != http.MethodPost || record["path"] != "/api/v1/items" {
		t.Fatalf("unexpected log: %+v", record)
	}
	if record["status"] != float64(http.StatusCreated) {
		t.Fatalf("status = %v", record["status"])
	}
	if record["remote_ip"] != "[REDACTED]" {
		t.Fatalf("remote_ip = %v", record["remote_ip"])
	}
	if strings.Contains(logs.String(), "super-secret") {
		t.Fatalf("query string leaked into logs: %s", logs.String())
	}
	if record["request_id"] == "" {
		t.Fatalf("request_id missing: %+v", record)
	}
}

func TestSecurityHeaders(t *testing.T) {
	handler := httpx.SecurityHeaders()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
	}
	for header, value := range want {
		if got := recorder.Header().Get(header); got != value {
			t.Errorf("%s = %q, want %q", header, got, value)
		}
	}
}

func TestSecurityHeadersPreserveHandlerValues(t *testing.T) {
	handler := httpx.SecurityHeaders()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if got := recorder.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
}

func TestSecurityHeadersConfig(t *testing.T) {
	handler := httpx.SecurityHeaders(httpx.SecurityHeadersConfig{
		HSTSMaxAge:            365 * 24 * time.Hour,
		HSTSIncludeSubDomains: true,
		HSTSPreload:           true,
		ContentSecurityPolicy: "default-src 'none'",
		FrameOptions:          "SAMEORIGIN",
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if got := recorder.Header().Get("Strict-Transport-Security"); got != "max-age=31536000; includeSubDomains; preload" {
		t.Fatalf("HSTS = %q", got)
	}
	if got := recorder.Header().Get("Content-Security-Policy"); got != "default-src 'none'" {
		t.Fatalf("CSP = %q", got)
	}
	if got := recorder.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
}

func TestChainOrder(t *testing.T) {
	var order []string
	middleware := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name+":before")
				next.ServeHTTP(w, r)
				order = append(order, name+":after")
			})
		}
	}

	handler := httpx.Chain(middleware("outer"), middleware("inner"))(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { order = append(order, "handler") },
	))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	want := []string{"outer:before", "inner:before", "handler", "inner:after", "outer:after"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestRequestIDIsAvailableAfterMiddleware(t *testing.T) {
	handler := httpx.RequestID(logger.Nop())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if logger.RequestID(r.Context()) == "" {
			t.Error("request id missing from context")
		}
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestTimeoutWritesGatewayTimeout(t *testing.T) {
	handler := httpx.Chain(
		httpx.RequestID(logger.Nop()),
		httpx.Timeout(20*time.Millisecond),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"request_timeout"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestTimeoutKeepsStartedResponse(t *testing.T) {
	handler := httpx.Timeout(10 * time.Millisecond)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		<-r.Context().Done()
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestTimeoutDisabled(t *testing.T) {
	called := false
	handler := httpx.Timeout(0)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = r.Context().Deadline()
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !called {
		t.Fatal("handler was not called")
	}
}

func TestMaxBodyBytes(t *testing.T) {
	handler := httpx.MaxBodyBytes(16)(decodeHandler(0))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, postJSON(`{"name":"a value longer than sixteen bytes"}`))

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"payload_too_large"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}
