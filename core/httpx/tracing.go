package httpx

import (
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/Night565/backend_kit/core/logger"
)

const tracingScope = "github.com/Night565/backend_kit/core/httpx"

type TracingConfig struct {
	Provider   trace.TracerProvider
	Propagator propagation.TextMapPropagator
	RouteFunc  func(*http.Request) string
	Skip       func(*http.Request) bool
}

func Tracing(cfg TracingConfig) func(http.Handler) http.Handler {
	if cfg.Provider == nil {
		return func(next http.Handler) http.Handler { return next }
	}

	propagator := cfg.Propagator
	if propagator == nil {
		propagator = propagation.TraceContext{}
	}
	tracer := cfg.Provider.Tracer(tracingScope)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cfg.Skip != nil && cfg.Skip(r) {
				next.ServeHTTP(w, r)
				return
			}

			ctx := propagator.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
			ctx, span := tracer.Start(ctx, r.Method, trace.WithSpanKind(trace.SpanKindServer))
			defer span.End()

			span.SetAttributes(
				attribute.String("http.request.method", r.Method),
				attribute.String("url.path", r.URL.Path),
			)
			if requestID := logger.RequestID(ctx); requestID != "" {
				span.SetAttributes(attribute.String("request.id", requestID))
			}
			if spanContext := span.SpanContext(); spanContext.IsValid() {
				ctx = logger.WithLogger(ctx, logger.FromContext(ctx).With(
					"trace_id", spanContext.TraceID().String(),
					"span_id", spanContext.SpanID().String(),
				))
			}

			recorder := &responseRecorder{ResponseWriter: w}
			next.ServeHTTP(recorder, r.WithContext(ctx))

			if route := tracingRoute(cfg, r); route != "" {
				span.SetName(r.Method + " " + route)
				span.SetAttributes(attribute.String("http.route", route))
			}

			status := recorder.StatusCode()
			if status == 0 {
				status = http.StatusOK
			}
			span.SetAttributes(attribute.Int("http.response.status_code", status))
			if status >= http.StatusInternalServerError {
				span.SetStatus(codes.Error, http.StatusText(status))
			}
		})
	}
}

func tracingRoute(cfg TracingConfig, r *http.Request) string {
	if cfg.RouteFunc != nil {
		if route := cfg.RouteFunc(r); route != "" {
			return route
		}
	}
	if r.Pattern != "" {
		return r.Pattern
	}
	return "unmatched"
}
