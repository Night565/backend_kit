package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
)

func TestSlogRecordsSuccess(t *testing.T) {
	var output bytes.Buffer
	log, err := logger.NewWithWriter(logger.Config{Level: "debug", Format: "json"}, &output)
	if err != nil {
		t.Fatalf("NewWithWriter() error = %v", err)
	}

	auditor := New(log)
	ctx := logger.WithRequest(context.Background(), log, "request-1")
	auditor.Record(ctx, ports.AuditEvent{
		Action:    "login",
		Outcome:   ports.AuditOutcomeSuccess,
		UserID:    uuid.MustParse("11111111-1111-7111-8111-111111111111"),
		SessionID: uuid.MustParse("22222222-2222-7222-8222-222222222222"),
		IP:        "203.0.113.10",
		UserAgent: "test-agent",
	})

	record := decodeRecord(t, &output)
	if record["level"] != "INFO" {
		t.Fatalf("level = %v, want INFO", record["level"])
	}
	if record["msg"] != "auth audit" {
		t.Fatalf("msg = %v, want auth audit", record["msg"])
	}
	if record["request_id"] != "request-1" {
		t.Fatalf("request_id = %v, want request-1", record["request_id"])
	}
	if record["action"] != "login" {
		t.Fatalf("action = %v, want login", record["action"])
	}
	if record["user_id"] != "11111111-1111-7111-8111-111111111111" {
		t.Fatalf("user_id = %v", record["user_id"])
	}
	if record["ip"] != "[REDACTED]" {
		t.Fatalf("ip = %v", record["ip"])
	}
	if record["user_agent"] != "[REDACTED]" {
		t.Fatalf("user_agent = %v", record["user_agent"])
	}
}

func TestSlogRecordsFailureAtWarn(t *testing.T) {
	var output bytes.Buffer
	log, err := logger.NewWithWriter(logger.Config{Level: "debug", Format: "json"}, &output)
	if err != nil {
		t.Fatalf("NewWithWriter() error = %v", err)
	}

	auditor := New(log)
	auditor.Record(context.Background(), ports.AuditEvent{
		Action:  "login",
		Outcome: ports.AuditOutcomeFailure,
		Reason:  "invalid_password",
	})

	record := decodeRecord(t, &output)
	if record["level"] != "WARN" {
		t.Fatalf("level = %v, want WARN", record["level"])
	}
	if record["reason"] != "invalid_password" {
		t.Fatalf("reason = %v, want invalid_password", record["reason"])
	}
}

func TestSlogDoesNotLeakSecrets(t *testing.T) {
	var output bytes.Buffer
	log, err := logger.NewWithWriter(logger.Config{Level: "debug", Format: "json"}, &output)
	if err != nil {
		t.Fatalf("NewWithWriter() error = %v", err)
	}

	auditor := New(log)
	auditor.Record(context.Background(), ports.AuditEvent{
		Action:  "login",
		Outcome: ports.AuditOutcomeFailure,
		Reason:  "invalid_password",
	})

	line := strings.ToLower(output.String())
	for _, forbidden := range []string{"password=", "token=", "email=", "secret="} {
		if strings.Contains(line, forbidden) {
			t.Fatalf("audit log contains forbidden value %q: %s", forbidden, line)
		}
	}
}

func decodeRecord(t *testing.T, output *bytes.Buffer) map[string]any {
	t.Helper()

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &record); err != nil {
		t.Fatalf("decode log record: %v", err)
	}
	return record
}
