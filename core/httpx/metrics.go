package httpx

import (
	"net/http"
	"time"

	"github.com/Night565/backend_kit/core/logger"
)

type RequestMetrics struct {
	Method    string
	Route     string
	Status    int
	Duration  time.Duration
	RequestID string
	ClientIP  string
}

type Metrics interface {
	ObserveRequest(RequestMetrics)
}

type InFlightMetrics interface {
	RequestStarted(method string)
	RequestFinished(method string)
}

type NoopMetrics struct{}

func (NoopMetrics) ObserveRequest(RequestMetrics) {}

type MetricsConfig struct {
	Metrics   Metrics
	RouteFunc func(*http.Request) string
	Skip      func(*http.Request) bool
}

func MetricsMiddleware(cfg MetricsConfig) func(http.Handler) http.Handler {
	metrics := cfg.Metrics
	if metrics == nil {
		metrics = NoopMetrics{}
	}
	inFlight, _ := metrics.(InFlightMetrics)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cfg.Skip != nil && cfg.Skip(r) {
				next.ServeHTTP(w, r)
				return
			}

			if inFlight != nil {
				inFlight.RequestStarted(r.Method)
				defer inFlight.RequestFinished(r.Method)
			}

			start := time.Now()
			recorder := &responseRecorder{ResponseWriter: w}
			next.ServeHTTP(recorder, r)

			status := recorder.StatusCode()
			if status == 0 {
				status = http.StatusOK
			}

			route := ""
			if cfg.RouteFunc != nil {
				route = cfg.RouteFunc(r)
			}
			if route == "" {
				route = r.Pattern
			}
			if route == "" {
				route = "unmatched"
			}

			metrics.ObserveRequest(RequestMetrics{
				Method:    r.Method,
				Route:     route,
				Status:    status,
				Duration:  time.Since(start),
				RequestID: logger.RequestID(r.Context()),
				ClientIP:  RequestIP(r),
			})
		})
	}
}
