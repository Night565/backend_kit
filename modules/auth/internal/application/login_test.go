package application

import (
	"context"
	stderrors "errors"
	"testing"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

func TestLogin(t *testing.T) {
	ts := newTestService(t, false)
	ts.addUser("user@example.com", "password123", domain.RoleUser)

	result, err := ts.service.Login(context.Background(), LoginInput{
		Email:     " User@Example.COM ",
		Password:  "password123",
		UserAgent: "test-agent",
		IP:        "203.0.113.10",
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if result.User.Email.String() != "user@example.com" {
		t.Fatalf("email = %q", result.User.Email)
	}
	if result.RawToken != "token-1" {
		t.Fatalf("raw token = %q", result.RawToken)
	}
	if len(ts.store.sessions.byID) != 1 {
		t.Fatalf("sessions = %d, want 1", len(ts.store.sessions.byID))
	}
	if ts.store.inTxCalls != 0 {
		t.Fatal("login must not open a transaction")
	}
}

func TestLoginUnknownEmailUsesDummyHash(t *testing.T) {
	ts := newTestService(t, false)

	_, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "missing@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeUnauthorized)
	if ts.hasher.compareCalls != 1 {
		t.Fatalf("Compare calls = %d, want 1", ts.hasher.compareCalls)
	}
}

func TestLoginInvalidEmailUsesDummyHash(t *testing.T) {
	ts := newTestService(t, false)

	_, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "bad",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeUnauthorized)
	if ts.hasher.compareCalls != 1 {
		t.Fatalf("Compare calls = %d, want 1", ts.hasher.compareCalls)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	ts := newTestService(t, false)
	ts.addUser("user@example.com", "password123", domain.RoleUser)

	_, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "wrong-password",
	})
	requireCode(t, err, apperrors.CodeUnauthorized)
	if len(ts.store.sessions.byID) != 0 {
		t.Fatal("failed login must not create a session")
	}
}

func TestLoginStorageError(t *testing.T) {
	ts := newTestService(t, false)
	ts.store.users.byEmailErr = stderrors.New("select failed")

	_, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeInternal)
}

func TestLoginSessionError(t *testing.T) {
	ts := newTestService(t, false)
	ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.store.sessions.createErr = stderrors.New("insert failed")

	_, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeInternal)
}

func TestLoginTokenError(t *testing.T) {
	ts := newTestService(t, false)
	ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.tokens.generateErr = stderrors.New("token failed")

	_, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeInternal)
}

func TestLoginDisabledUser(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	stored := ts.store.users.byID[user.ID]
	stored.Status = domain.UserStatusDisabled
	ts.store.users.byID[user.ID] = stored

	_, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeUnauthorized)
	if len(ts.store.sessions.byID) != 0 {
		t.Fatal("disabled user must not receive a session")
	}
	if !ts.auditor.has("login", ports.AuditOutcomeFailure, "disabled") {
		t.Fatalf("audit events = %+v", ts.auditor.events)
	}
}

func TestLoginRehashesPassword(t *testing.T) {
	ts := newTestService(t, false)
	ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.hasher.needsRehash = true
	ts.hasher.hashValue = "hash:rehashed"

	result, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if stored := ts.store.users.byID[result.User.ID]; stored.PasswordHash != "hash:rehashed" {
		t.Fatalf("stored password hash = %q", stored.PasswordHash)
	}
	if result.User.PasswordHash != "hash:rehashed" {
		t.Fatalf("returned password hash = %q", result.User.PasswordHash)
	}
	if !ts.auditor.has("password_rehash", ports.AuditOutcomeSuccess, "") {
		t.Fatalf("audit events = %+v", ts.auditor.events)
	}
}

func TestLoginRehashStorageErrorDoesNotBlockLogin(t *testing.T) {
	ts := newTestService(t, false)
	ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.hasher.needsRehash = true
	ts.store.users.updateErr = stderrors.New("update failed")

	if _, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if !ts.auditor.has("password_rehash", ports.AuditOutcomeFailure, "storage_error") {
		t.Fatalf("audit events = %+v", ts.auditor.events)
	}
}

func TestLoginRehashConflictDoesNotBlockLogin(t *testing.T) {
	ts := newTestService(t, false)
	ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.hasher.needsRehash = true
	ts.store.users.updateConflict = true

	if _, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if !ts.auditor.has("password_rehash", ports.AuditOutcomeFailure, "concurrent_update") {
		t.Fatalf("audit events = %+v", ts.auditor.events)
	}
}
