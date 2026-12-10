package logger

import (
	"context"
	"log/slog"
)

type contextKey int

const (
	loggerKey contextKey = iota
	requestIDKey
)

// WithLogger stores a logger in the context. Delivery layers use it to pass the
// request-scoped logger down without threading it through every function.
func WithLogger(ctx context.Context, log *slog.Logger) context.Context {
	if log == nil {
		return ctx
	}
	return context.WithValue(ctx, loggerKey, log)
}

// FromContext returns the logger stored in ctx, falling back to slog.Default.
func FromContext(ctx context.Context) *slog.Logger {
	if ctx == nil {
		return slog.Default()
	}
	if log, ok := ctx.Value(loggerKey).(*slog.Logger); ok && log != nil {
		return log
	}
	return slog.Default()
}

// WithRequestID stores the current request ID in the context.
func WithRequestID(ctx context.Context, requestID string) context.Context {
	if requestID == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDKey, requestID)
}

// RequestID returns the request ID from the context, or an empty string.
func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// WithRequest attaches both a logger and a request ID to the context. The
// returned logger includes the request_id attribute for correlation.
func WithRequest(ctx context.Context, log *slog.Logger, requestID string) context.Context {
	ctx = WithRequestID(ctx, requestID)
	if log != nil && requestID != "" {
		log = log.With(slog.String("request_id", requestID))
	}
	return WithLogger(ctx, log)
}
