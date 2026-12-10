package application

import (
	"context"
	stderrors "errors"
	"strings"
	"testing"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

func TestRegisterCreatesUserAndSession(t *testing.T) {
	ts := newTestService(t, true)

	result, err := ts.service.Register(context.Background(), RegisterInput{
		Email:     " User@Example.COM ",
		Password:  "password123",
		UserAgent: "test-agent",
		IP:        "203.0.113.10",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if got, want := result.User.Email.String(), "user@example.com"; got != want {
		t.Fatalf("email = %q, want %q", got, want)
	}
	if result.User.Role != domain.RoleUser {
		t.Fatalf("role = %q, want %q", result.User.Role, domain.RoleUser)
	}
	if result.User.Status != domain.UserStatusActive {
		t.Fatalf("status = %q, want %q", result.User.Status, domain.UserStatusActive)
	}
	if result.User.ID.Version() != 7 {
		t.Fatalf("user ID version = %d, want 7", result.User.ID.Version())
	}
	if result.User.PasswordHash != "hash:password123" {
		t.Fatalf("password hash = %q", result.User.PasswordHash)
	}
	if result.RawToken != "token-1" {
		t.Fatalf("raw token = %q, want token-1", result.RawToken)
	}
	if !result.Session.ExpiresAt.Equal(ts.now.Add(DefaultSessionTTL)) {
		t.Fatalf("expires at = %v, want %v", result.Session.ExpiresAt, ts.now.Add(DefaultSessionTTL))
	}
	if result.Session.UserAgent != "test-agent" || result.Session.IP != "203.0.113.10" {
		t.Fatalf("session metadata = %q/%q", result.Session.UserAgent, result.Session.IP)
	}
	if ts.store.inTxCalls != 1 {
		t.Fatalf("InTx calls = %d, want 1", ts.store.inTxCalls)
	}
	if len(ts.store.users.byID) != 1 {
		t.Fatalf("users = %d, want 1", len(ts.store.users.byID))
	}
	if len(ts.store.sessions.byID) != 1 {
		t.Fatalf("sessions = %d, want 1", len(ts.store.sessions.byID))
	}
	event, ok := ts.auditor.last()
	if !ok || event.Action != "register" || event.Outcome != ports.AuditOutcomeSuccess || event.UserID != result.User.ID {
		t.Fatalf("audit event = %+v", event)
	}
}

func TestRegisterClosed(t *testing.T) {
	ts := newTestService(t, false)

	_, err := ts.service.Register(context.Background(), RegisterInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeForbidden)
	if len(ts.store.users.byID) != 0 {
		t.Fatal("closed registration must not create users")
	}
}

func TestRegisterValidation(t *testing.T) {
	tests := []struct {
		name     string
		email    string
		password string
		field    string
		code     string
	}{
		{name: "empty email", email: " ", password: "password123", field: "email", code: "required"},
		{name: "invalid email", email: "not-an-email", password: "password123", field: "email", code: "email"},
		{name: "short password", email: "user@example.com", password: "short", field: "password", code: "min"},
		{name: "nul byte", email: "user@example.com", password: "password\x00", field: "password", code: "invalid"},
		{name: "long password", email: "user@example.com", password: strings.Repeat("a", MaxPasswordBytes+1), field: "password", code: "max"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ts := newTestService(t, true)
			_, err := ts.service.Register(context.Background(), RegisterInput{
				Email:    test.email,
				Password: test.password,
			})
			requireDetail(t, err, test.field, test.code)
		})
	}
}

func TestRegisterConflict(t *testing.T) {
	ts := newTestService(t, true)
	ts.addUser("user@example.com", "password123", domain.RoleUser)

	_, err := ts.service.Register(context.Background(), RegisterInput{
		Email:    "USER@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeConflict)
	if len(ts.store.users.byID) != 1 {
		t.Fatal("conflict must not create a second user")
	}
	if len(ts.store.sessions.byID) != 0 {
		t.Fatal("conflict must not create a session")
	}
}

func TestRegisterHashError(t *testing.T) {
	ts := newTestService(t, true)
	ts.hasher.hashErr = stderrors.New("hash failed")

	_, err := ts.service.Register(context.Background(), RegisterInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeInternal)
}

func TestRegisterTokenError(t *testing.T) {
	ts := newTestService(t, true)
	ts.tokens.generateErr = stderrors.New("token failed")

	_, err := ts.service.Register(context.Background(), RegisterInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeInternal)
}

func TestRegisterSessionErrorRollsBack(t *testing.T) {
	ts := newTestService(t, true)
	ts.store.sessions.createErr = stderrors.New("insert failed")

	_, err := ts.service.Register(context.Background(), RegisterInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeInternal)
	if len(ts.store.users.byID) != 0 {
		t.Fatal("failed transaction must roll back the user")
	}
	if len(ts.store.sessions.byID) != 0 {
		t.Fatal("failed transaction must not keep the session")
	}
}
