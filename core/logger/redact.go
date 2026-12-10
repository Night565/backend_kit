package logger

import (
	"context"
	"log/slog"
	"strings"
)

// redactedValue replaces any attribute that looks like a secret.
const redactedValue = "[REDACTED]"

// sensitiveParts are matched against normalized attribute keys. Matching is
// intentionally broad: over-redacting a log line is harmless, leaking a
// credential is not.
var sensitiveParts = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"authorization",
	"cookie",
	"apikey",
	"privatekey",
	"dsn",
	"databaseurl",
	"connectionstring",
}

// redactHandler wraps another handler and strips sensitive attributes.
type redactHandler struct {
	handler slog.Handler
}

func (h redactHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.handler.Enabled(ctx, level)
}

func (h redactHandler) Handle(ctx context.Context, record slog.Record) error {
	clean := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		clean.AddAttrs(redactAttr(attr))
		return true
	})
	return h.handler.Handle(ctx, clean)
}

func (h redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, len(attrs))
	for i, attr := range attrs {
		clean[i] = redactAttr(attr)
	}
	return redactHandler{handler: h.handler.WithAttrs(clean)}
}

func (h redactHandler) WithGroup(name string) slog.Handler {
	return redactHandler{handler: h.handler.WithGroup(name)}
}

func redactAttr(attr slog.Attr) slog.Attr {
	if isSensitiveKey(attr.Key) {
		return slog.String(attr.Key, redactedValue)
	}

	value := attr.Value.Resolve()
	// A slog.Attr passed as a value (for example "request", slog.Group(...))
	// arrives wrapped in an Any value; unwrap it so its children are redacted.
	if value.Kind() == slog.KindAny {
		if nested, ok := value.Any().(slog.Attr); ok {
			value = nested.Value.Resolve()
		}
	}
	if value.Kind() != slog.KindGroup {
		return slog.Attr{Key: attr.Key, Value: value}
	}

	group := value.Group()
	clean := make([]slog.Attr, len(group))
	for i, child := range group {
		clean[i] = redactAttr(child)
	}
	return slog.Attr{Key: attr.Key, Value: slog.GroupValue(clean...)}
}

func isSensitiveKey(key string) bool {
	normalized := strings.NewReplacer("-", "", "_", "", ".", "").Replace(strings.ToLower(key))
	for _, part := range sensitiveParts {
		if strings.Contains(normalized, part) {
			return true
		}
	}
	return false
}
