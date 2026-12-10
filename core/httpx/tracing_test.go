package httpx_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/Night565/backend_kit/core/httpx"
)

func newTracingProvider(t *testing.T) (*sdktrace.TracerProvider, *tracetest.SpanRecorder) {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	return provider, recorder
}

func tracingHandler(t *testing.T, provider trace.TracerProvider, status int) http.Handler {
	t.Helper()
	return httpx.Tracing(httpx.TracingConfig{
		Provider: provider,
		RouteFunc: func(r *http.Request) string {
			return "/api/v1/items"
		},
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
	}))
}

func TestTracingCreatesServerSpan(t *testing.T) {
	provider, recorder := newTracingProvider(t)
	handler := tracingHandler(t, provider, http.StatusCreated)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/items", nil)
	request.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("spans = %d", len(spans))
	}
	span := spans[0]

	if span.Name() != "POST /api/v1/items" {
		t.Fatalf("name = %q", span.Name())
	}
	if span.SpanKind() != trace.SpanKindServer {
		t.Fatalf("kind = %v", span.SpanKind())
	}
	if span.SpanContext().TraceID().String() != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("trace id = %s", span.SpanContext().TraceID())
	}
	if span.Parent().SpanID().String() != "00f067aa0ba902b7" {
		t.Fatalf("parent span id = %s", span.Parent().SpanID())
	}

	attributes := map[string]any{}
	for _, attr := range span.Attributes() {
		attributes[string(attr.Key)] = attr.Value.AsInterface()
	}
	if attributes["http.request.method"] != "POST" {
		t.Fatalf("method attribute = %v", attributes["http.request.method"])
	}
	if attributes["http.route"] != "/api/v1/items" {
		t.Fatalf("route attribute = %v", attributes["http.route"])
	}
	if attributes["http.response.status_code"] != int64(http.StatusCreated) {
		t.Fatalf("status attribute = %v", attributes["http.response.status_code"])
	}
}

func TestTracingMarksServerErrors(t *testing.T) {
	provider, recorder := newTracingProvider(t)
	handler := tracingHandler(t, provider, http.StatusInternalServerError)

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/items", nil))

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("spans = %d", len(spans))
	}
	if spans[0].Status().Code != codes.Error {
		t.Fatalf("status = %v", spans[0].Status())
	}
}

func TestTracingDisabledWithoutProvider(t *testing.T) {
	called := false
	handler := httpx.Tracing(httpx.TracingConfig{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !called {
		t.Fatal("handler was not called")
	}
}

func TestTracingSkipsConfiguredRequests(t *testing.T) {
	provider, recorder := newTracingProvider(t)
	handler := httpx.Tracing(httpx.TracingConfig{
		Provider: provider,
		Skip: func(r *http.Request) bool {
			return r.URL.Path == "/health/live"
		},
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health/live", nil))

	if len(recorder.Ended()) != 0 {
		t.Fatalf("spans = %d", len(recorder.Ended()))
	}
}

func TestTracingAddsTraceIDsToAccessLog(t *testing.T) {
	provider, _ := newTracingProvider(t)
	log, logs := testLogger(t)

	handler := httpx.Chain(
		httpx.RequestID(log),
		httpx.Tracing(httpx.TracingConfig{Provider: provider}),
		httpx.AccessLog(log),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))

	output := logs.String()
	if !strings.Contains(output, `"trace_id":`) {
		t.Fatalf("trace_id is missing: %s", output)
	}
	if !strings.Contains(output, `"span_id":`) {
		t.Fatalf("span_id is missing: %s", output)
	}
}

func TestTracingUsesPatternFallback(t *testing.T) {
	provider, recorder := newTracingProvider(t)

	handler := httpx.Tracing(httpx.TracingConfig{Provider: provider})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}),
	)
	request := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	request.Pattern = "/health/live"
	handler.ServeHTTP(httptest.NewRecorder(), request)

	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].Name() != "GET /health/live" {
		t.Fatalf("spans = %+v", spans)
	}
}
