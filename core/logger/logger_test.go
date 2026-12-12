package logger_test

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/Night565/backend_kit/core/logger"
)

func newTestLogger(t *testing.T, cfg logger.Config) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	log, err := logger.NewWithWriter(cfg, buf)
	if err != nil {
		t.Fatalf("NewWithWriter: %v", err)
	}
	return log, buf
}

func TestJSONOutput(t *testing.T) {
	log, buf := newTestLogger(t, logger.Config{Level: "info", Format: "json"})
	log.Info("request handled", "method", "GET")

	var record map[string]any
	if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
		t.Fatalf("decode log line: %v\n%s", err, buf.String())
	}
	if record["msg"] != "request handled" {
		t.Errorf("msg = %v", record["msg"])
	}
	if record["method"] != "GET" {
		t.Errorf("method = %v", record["method"])
	}
	if record["level"] != "INFO" {
		t.Errorf("level = %v", record["level"])
	}
}

func TestLevelFiltering(t *testing.T) {
	log, buf := newTestLogger(t, logger.Config{Level: "warn", Format: "json"})
	log.Debug("debug message")
	log.Info("info message")
	log.Warn("warn message")

	if strings.Contains(buf.String(), "debug message") || strings.Contains(buf.String(), "info message") {
		t.Fatalf("filtered levels were logged: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "warn message") {
		t.Fatalf("warn message was not logged: %s", buf.String())
	}
}

func TestSensitiveAttributesAreRedacted(t *testing.T) {
	log, buf := newTestLogger(t, logger.Config{Level: "debug", Format: "json"})

	log.Info("login",
		"password", "p@ssw0rd",
		"access_token", "tok_123",
		slog.Group("request",
			slog.String("cookie", "session=abc"),
			slog.String("user_id", "42"),
		),
	)
	log.With("authorization", "Bearer xyz").Info("proxied")
	log.WithGroup("db").Info("connected", "dsn", "postgres://user:secret@host/db")

	output := buf.String()
	for _, secret := range []string{"p@ssw0rd", "tok_123", "session=abc", "Bearer xyz", "postgres://user:secret@host/db"} {
		if strings.Contains(output, secret) {
			t.Errorf("log output leaked %q: %s", secret, output)
		}
	}
	if !strings.Contains(output, "user_id") {
		t.Errorf("non-sensitive attribute was removed: %s", output)
	}
	if strings.Count(output, "[REDACTED]") < 5 {
		t.Errorf("expected at least 5 redactions: %s", output)
	}
}

func TestErrorAndPanicValuesAreSanitized(t *testing.T) {
	log, buf := newTestLogger(t, logger.Config{Level: "debug", Format: "json"})

	log.Error("request failed",
		"error", stderrors.New("secret=abc for alice@example.com"),
		"cause", "token=deadbeef",
		"panic", "boom secret=xyz",
	)
	log.Error("generic failure", "error", stderrors.New("connection refused"))

	output := buf.String()
	for _, secret := range []string{"secret=abc", "alice@example.com", "token=deadbeef", "secret=xyz"} {
		if strings.Contains(output, secret) {
			t.Errorf("log output leaked %q: %s", secret, output)
		}
	}
	if !strings.Contains(output, "connection refused") {
		t.Errorf("safe error message was removed: %s", output)
	}
}

func TestContextRequestID(t *testing.T) {
	log, buf := newTestLogger(t, logger.Config{Level: "info", Format: "json"})
	ctx := logger.WithRequest(context.Background(), log, "req-42")

	if got := logger.RequestID(ctx); got != "req-42" {
		t.Fatalf("RequestID = %q", got)
	}
	logger.FromContext(ctx).Info("handled")

	if !strings.Contains(buf.String(), `"request_id":"req-42"`) {
		t.Fatalf("request_id missing from log: %s", buf.String())
	}
}

func TestFromContextFallsBackToDefault(t *testing.T) {
	if logger.FromContext(context.Background()) == nil {
		t.Fatal("FromContext returned nil")
	}
	if logger.FromContext(context.TODO()) == nil {
		t.Fatal("FromContext(nil) returned nil")
	}
	if got := logger.RequestID(context.Background()); got != "" {
		t.Fatalf("RequestID = %q, want empty", got)
	}
}

func TestInvalidConfig(t *testing.T) {
	if _, err := logger.NewWithWriter(logger.Config{Format: "xml"}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected an error for an unsupported format")
	}
	if _, err := logger.NewWithWriter(logger.Config{Level: "verbose"}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected an error for an unsupported level")
	}
}

func TestNopLogger(t *testing.T) {
	logger.Nop().Info("nothing happens")
}
