package prommetrics

import (
	"net/http"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/Night565/backend_kit/core/httpx"
)

var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type Metrics struct {
	registry    *prometheus.Registry
	requests    *prometheus.CounterVec
	duration    *prometheus.HistogramVec
	inFlight    *prometheus.GaugeVec
	rateLimit   *prometheus.CounterVec
	idempotency *prometheus.CounterVec
}

func New() *Metrics {
	return NewWithRegistry(prometheus.NewRegistry())
}

func NewWithRegistry(registry *prometheus.Registry) *Metrics {
	metrics := &Metrics{
		registry: registry,
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "kit",
			Subsystem: "http",
			Name:      "requests_total",
			Help:      "Total number of HTTP requests.",
		}, []string{"method", "route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "kit",
			Subsystem: "http",
			Name:      "request_duration_seconds",
			Help:      "HTTP request duration in seconds.",
			Buckets:   durationBuckets,
		}, []string{"method", "route"}),
		inFlight: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "kit",
			Subsystem: "http",
			Name:      "requests_in_flight",
			Help:      "Number of HTTP requests currently being served.",
		}, []string{"method"}),
		rateLimit: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "kit",
			Subsystem: "rate_limit",
			Name:      "decisions_total",
			Help:      "Total number of rate limit decisions.",
		}, []string{"outcome"}),
		idempotency: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "kit",
			Subsystem: "idempotency",
			Name:      "requests_total",
			Help:      "Total number of idempotency middleware outcomes.",
		}, []string{"outcome"}),
	}
	registry.MustRegister(metrics.requests, metrics.duration, metrics.inFlight, metrics.rateLimit, metrics.idempotency)
	return metrics
}

func (m *Metrics) ObserveRequest(request httpx.RequestMetrics) {
	m.requests.WithLabelValues(request.Method, request.Route, strconv.Itoa(request.Status)).Inc()
	m.duration.WithLabelValues(request.Method, request.Route).Observe(request.Duration.Seconds())
}

func (m *Metrics) RequestStarted(method string) {
	m.inFlight.WithLabelValues(method).Inc()
}

func (m *Metrics) RequestFinished(method string) {
	m.inFlight.WithLabelValues(method).Dec()
}

func (m *Metrics) ObserveRateLimit(event httpx.RateLimitEvent) {
	m.rateLimit.WithLabelValues(normalizeOutcome(event.Outcome)).Inc()
}

func (m *Metrics) ObserveIdempotency(event httpx.IdempotencyEvent) {
	m.idempotency.WithLabelValues(normalizeOutcome(event.Outcome)).Inc()
}

func normalizeOutcome(outcome string) string {
	if outcome == "" {
		return "unknown"
	}
	return outcome
}

func (m *Metrics) Registry() *prometheus.Registry { return m.registry }

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}
