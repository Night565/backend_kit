package logger

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
)

const redactedValue = "[REDACTED]"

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

var sensitiveKeys = map[string]struct{}{
	"ip":        {},
	"remoteip":  {},
	"clientip":  {},
	"peerip":    {},
	"email":     {},
	"useragent": {},
}

var sensitiveValueKeys = map[string]struct{}{
	"error":        {},
	"cause":        {},
	"panic":        {},
	"lasterror":    {},
	"errormessage": {},
}

var (
	secretPattern = regexp.MustCompile(`(?i)\b(password|passwd|secret|token|authorization|cookie|dsn|apikey|api_key|private_key)\s*[:=]\s*\S+`)
	emailPattern  = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

func sanitizeText(value string) string {
	value = secretPattern.ReplaceAllStringFunc(value, func(match string) string {
		name, _, found := strings.Cut(match, "=")
		if !found {
			name, _, _ = strings.Cut(match, ":")
		}
		return strings.TrimSpace(name) + "=[REDACTED]"
	})
	return emailPattern.ReplaceAllString(value, "[REDACTED]")
}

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
	if isSensitiveValueKey(attr.Key) {
		value := attr.Value.Resolve()
		if value.Kind() == slog.KindAny {
			if err, ok := value.Any().(error); ok {
				return slog.String(attr.Key, sanitizeText(err.Error()))
			}
		}
		return slog.String(attr.Key, sanitizeText(fmt.Sprint(value.Any())))
	}

	value := attr.Value.Resolve()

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
	if _, ok := sensitiveKeys[normalized]; ok {
		return true
	}
	for _, part := range sensitiveParts {
		if strings.Contains(normalized, part) {
			return true
		}
	}
	return false
}

func isSensitiveValueKey(key string) bool {
	normalized := strings.NewReplacer("-", "", "_", "", ".", "").Replace(strings.ToLower(key))
	_, ok := sensitiveValueKeys[normalized]
	return ok
}
