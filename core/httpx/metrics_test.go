package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/httpx"
)

type recordingMetrics struct {
	observed []httpx.RequestMetrics
	started  int
	finished int
}

func (m *recordingMetrics) ObserveRequest(request httpx.RequestMetrics) {
	m.observed = append(m.observed, request)
}

func (m *recordingMetrics) RequestStarted(string) {
	m.started++
}

func (m *recordingMetrics) RequestFinished(string) {
	m.finished++
}

func TestMetricsMiddleware(t *testing.T) {
	metrics := &recordingMetrics{}
	handler := httpx.MetricsMiddleware(httpx.MetricsConfig{
		Metrics: metrics,
		RouteFunc: func(r *http.Request) string {
			return "/api/v1/items"
		},
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/items", nil))

	if len(metrics.observed) != 1 {
		t.Fatalf("observed = %d", len(metrics.observed))
	}
	request := metrics.observed[0]
	if request.Method != http.MethodPost || request.Route != "/api/v1/items" || request.Status != http.StatusCreated {
		t.Fatalf("unexpected metrics: %+v", request)
	}
	if request.Duration <= 0 || request.Duration > time.Minute {
		t.Fatalf("duration = %v", request.Duration)
	}
	if metrics.started != 1 || metrics.finished != 1 {
		t.Fatalf("in-flight = %d/%d", metrics.started, metrics.finished)
	}
}

func TestMetricsMiddlewareUsesPatternFallback(t *testing.T) {
	metrics := &recordingMetrics{}
	handler := httpx.MetricsMiddleware(httpx.MetricsConfig{Metrics: metrics})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}),
	)

	request := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	request.Pattern = "/health/live"
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if got := metrics.observed[0].Route; got != "/health/live" {
		t.Fatalf("route = %q", got)
	}
}

func TestMetricsMiddlewareSkips(t *testing.T) {
	metrics := &recordingMetrics{}
	handler := httpx.MetricsMiddleware(httpx.MetricsConfig{
		Metrics: metrics,
		Skip: func(r *http.Request) bool {
			return r.URL.Path == "/metrics"
		},
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if len(metrics.observed) != 0 {
		t.Fatalf("observed = %d", len(metrics.observed))
	}
}
