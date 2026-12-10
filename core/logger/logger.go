// Package logger builds the application logger on top of log/slog and guards
// against leaking secrets into logs.
//
// The returned logger always wraps its handler with a redaction layer, so
// attributes named password, token, authorization, cookie, dsn and similar are
// replaced with [REDACTED] even if a caller forgets to sanitize them.
package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
)

// Config controls logger construction.
type Config struct {
	// Level is one of debug, info, warn, error. Empty means info.
	Level string
	// Format is "json" or "text". Empty means json.
	Format string
	// AddSource includes the source file and line in each record.
	AddSource bool
}

// New builds a logger writing JSON to stdout by default.
func New(cfg Config) (*slog.Logger, error) {
	return NewWithWriter(cfg, os.Stdout)
}

// NewWithWriter builds a logger writing to w. It is used by tests and by
// applications that redirect logs to a file.
func NewWithWriter(cfg Config, w io.Writer) (*slog.Logger, error) {
	level, err := parseLevel(cfg.Level)
	if err != nil {
		return nil, err
	}

	opts := &slog.HandlerOptions{
		Level:     level,
		AddSource: cfg.AddSource,
	}

	var handler slog.Handler
	switch strings.ToLower(strings.TrimSpace(cfg.Format)) {
	case "", "json":
		handler = slog.NewJSONHandler(w, opts)
	case "text", "console":
		handler = slog.NewTextHandler(w, opts)
	default:
		return nil, fmt.Errorf("logger: unsupported format %q, want json or text", cfg.Format)
	}

	return slog.New(redactHandler{handler: handler}), nil
}

// Nop returns a logger that discards everything. It is useful in tests and in
// library code paths that must log only when configured.
func Nop() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func parseLevel(raw string) (slog.Level, error) {
	value := strings.TrimSpace(strings.ToLower(raw))
	if value == "" {
		return slog.LevelInfo, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return 0, fmt.Errorf("logger: unsupported level %q, want debug, info, warn or error", raw)
	}
	return level, nil
}
