package prommetrics_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/httpx/prommetrics"
)

func TestMetricsCollectRequest(t *testing.T) {
	metrics := prommetrics.New()
	handler := httpx.MetricsMiddleware(httpx.MetricsConfig{
		Metrics:   metrics,
		RouteFunc: func(r *http.Request) string { return "/api/v1/items" },
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/items", nil))

	families, err := metrics.Registry().Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	var requests, duration, inFlight bool
	for _, family := range families {
		switch family.GetName() {
		case "kit_http_requests_total":
			requests = true
			sample := family.GetMetric()[0]
			if sample.GetCounter().GetValue() != 1 {
				t.Fatalf("counter = %v", sample.GetCounter().GetValue())
			}
			labels := map[string]string{}
			for _, label := range sample.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			if labels["method"] != "GET" || labels["route"] != "/api/v1/items" || labels["status"] != "200" {
				t.Fatalf("labels = %v", labels)
			}
		case "kit_http_request_duration_seconds":
			duration = true
			if family.GetMetric()[0].GetHistogram().GetSampleCount() != 1 {
				t.Fatalf("histogram count = %d", family.GetMetric()[0].GetHistogram().GetSampleCount())
			}
		case "kit_http_requests_in_flight":
			inFlight = true
			if family.GetMetric()[0].GetGauge().GetValue() != 0 {
				t.Fatalf("in-flight gauge = %v", family.GetMetric()[0].GetGauge().GetValue())
			}
		}
	}

	if !requests || !duration || !inFlight {
		t.Fatalf("missing metrics: requests=%v duration=%v in_flight=%v", requests, duration, inFlight)
	}
}

func TestMetricsHandler(t *testing.T) {
	metrics := prommetrics.New()
	handler := httpx.MetricsMiddleware(httpx.MetricsConfig{
		Metrics: metrics,
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "kit_http_requests_total") {
		t.Fatalf("unexpected exposition: %s", recorder.Body.String())
	}
}

func TestMetricsRegistryIsolation(t *testing.T) {
	first := prommetrics.New()
	second := prommetrics.New()

	first.Registry().MustRegister(prometheus.NewCounter(prometheus.CounterOpts{Name: "first_only"}))

	firstFamilies, err := first.Registry().Gather()
	if err != nil {
		t.Fatalf("gather first: %v", err)
	}
	secondFamilies, err := second.Registry().Gather()
	if err != nil {
		t.Fatalf("gather second: %v", err)
	}

	if len(firstFamilies) != len(secondFamilies)+1 {
		t.Fatalf("registries are not isolated: %d vs %d", len(firstFamilies), len(secondFamilies))
	}
}

func TestMetricsCollectRateLimitAndIdempotency(t *testing.T) {
	metrics := prommetrics.New()
	metrics.ObserveRateLimit(httpx.RateLimitEvent{Outcome: httpx.RateLimitOutcomeDenied})
	metrics.ObserveRateLimit(httpx.RateLimitEvent{Outcome: httpx.RateLimitOutcomeAllowed})
	metrics.ObserveIdempotency(httpx.IdempotencyEvent{Outcome: httpx.IdempotencyOutcomeReplayed})

	families, err := metrics.Registry().Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	values := map[string]map[string]float64{}
	for _, family := range families {
		for _, metric := range family.GetMetric() {
			labels := map[string]string{}
			for _, label := range metric.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			if labels["outcome"] == "" {
				continue
			}
			if values[family.GetName()] == nil {
				values[family.GetName()] = map[string]float64{}
			}
			if metric.GetCounter() != nil {
				values[family.GetName()][labels["outcome"]] = metric.GetCounter().GetValue()
			}
		}
	}

	if values["kit_rate_limit_decisions_total"]["denied"] != 1 {
		t.Fatalf("rate limit denied = %v", values["kit_rate_limit_decisions_total"])
	}
	if values["kit_rate_limit_decisions_total"]["allowed"] != 1 {
		t.Fatalf("rate limit allowed = %v", values["kit_rate_limit_decisions_total"])
	}
	if values["kit_idempotency_requests_total"]["replayed"] != 1 {
		t.Fatalf("idempotency replayed = %v", values["kit_idempotency_requests_total"])
	}
}
