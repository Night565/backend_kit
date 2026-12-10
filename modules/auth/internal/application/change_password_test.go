package application

import (
	"context"
	stderrors "errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

func TestChangePassword(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	current := ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))
	ts.addSession(user.ID, "token-2", ts.now, nil, ts.now.Add(time.Hour))

	err := ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          user.ID,
		SessionID:       current.ID,
		CurrentPassword: "password123",
		NewPassword:     "newpassword123",
	})
	if err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}

	updated := ts.store.users.byID[user.ID]
	if updated.PasswordHash != "hash:newpassword123" {
		t.Fatalf("password hash = %q", updated.PasswordHash)
	}
	if !updated.UpdatedAt.Equal(ts.now) {
		t.Fatalf("updated at = %v, want %v", updated.UpdatedAt, ts.now)
	}
	if len(ts.store.sessions.byID) != 1 {
		t.Fatalf("sessions = %d, want 1", len(ts.store.sessions.byID))
	}
	if _, ok := ts.store.sessions.byID[current.ID]; !ok {
		t.Fatal("current session must be kept")
	}
	if ts.store.inTxCalls != 1 {
		t.Fatalf("InTx calls = %d, want 1", ts.store.inTxCalls)
	}
	if !ts.auditor.has("password_changed", ports.AuditOutcomeSuccess, "") {
		t.Fatalf("audit events = %+v", ts.auditor.events)
	}
}

func TestChangePasswordWrongCurrent(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	current := ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))

	err := ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          user.ID,
		SessionID:       current.ID,
		CurrentPassword: "wrong-password",
		NewPassword:     "newpassword123",
	})
	requireDetail(t, err, "current_password", "mismatch")
	if ts.store.users.byID[user.ID].PasswordHash != "hash:password123" {
		t.Fatal("password must not change")
	}
}

func TestChangePasswordSamePassword(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	current := ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))

	err := ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          user.ID,
		SessionID:       current.ID,
		CurrentPassword: "password123",
		NewPassword:     "password123",
	})
	requireDetail(t, err, "current_password", "mismatch")
}

func TestChangePasswordValidation(t *testing.T) {
	ts := newTestService(t, false)

	err := ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          uuid.New(),
		SessionID:       uuid.New(),
		CurrentPassword: "password123",
		NewPassword:     "short",
	})
	requireDetail(t, err, "new_password", "min")

	err = ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          uuid.New(),
		SessionID:       uuid.New(),
		CurrentPassword: "password123",
		NewPassword:     strings.Repeat("a", MaxPasswordBytes+1),
	})
	requireDetail(t, err, "new_password", "max")
}

func TestChangePasswordUnknownUser(t *testing.T) {
	ts := newTestService(t, false)

	err := ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          uuid.New(),
		SessionID:       uuid.New(),
		CurrentPassword: "password123",
		NewPassword:     "newpassword123",
	})
	requireCode(t, err, apperrors.CodeUnauthorized)
}

func TestChangePasswordStorageErrorRollsBack(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	current := ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))
	ts.addSession(user.ID, "token-2", ts.now, nil, ts.now.Add(time.Hour))
	ts.store.users.updateErr = stderrors.New("update failed")

	err := ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          user.ID,
		SessionID:       current.ID,
		CurrentPassword: "password123",
		NewPassword:     "newpassword123",
	})
	requireCode(t, err, apperrors.CodeInternal)
	if ts.store.users.byID[user.ID].PasswordHash != "hash:password123" {
		t.Fatal("failed transaction must roll back the password")
	}
	if len(ts.store.sessions.byID) != 2 {
		t.Fatalf("sessions = %d, want 2", len(ts.store.sessions.byID))
	}
}

func TestChangePasswordRevokeErrorRollsBack(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	current := ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))
	ts.addSession(user.ID, "token-2", ts.now, nil, ts.now.Add(time.Hour))
	ts.store.sessions.deleteOthersErr = stderrors.New("delete failed")

	err := ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          user.ID,
		SessionID:       current.ID,
		CurrentPassword: "password123",
		NewPassword:     "newpassword123",
	})
	requireCode(t, err, apperrors.CodeInternal)
	if ts.store.users.byID[user.ID].PasswordHash != "hash:password123" {
		t.Fatal("failed transaction must roll back the password")
	}
	if len(ts.store.sessions.byID) != 2 {
		t.Fatalf("sessions = %d, want 2", len(ts.store.sessions.byID))
	}
}

func TestChangePasswordHashError(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	current := ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))
	ts.hasher.hashErr = stderrors.New("hash failed")

	err := ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          user.ID,
		SessionID:       current.ID,
		CurrentPassword: "password123",
		NewPassword:     "newpassword123",
	})
	requireCode(t, err, apperrors.CodeInternal)
}

func TestChangePasswordConcurrentUpdate(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	current := ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))
	other := ts.addSession(user.ID, "token-2", ts.now, nil, ts.now.Add(time.Hour))
	ts.store.users.updateConflict = true

	err := ts.service.ChangePassword(context.Background(), ChangePasswordInput{
		UserID:          user.ID,
		SessionID:       current.ID,
		CurrentPassword: "password123",
		NewPassword:     "newpassword123",
	})
	requireCode(t, err, apperrors.CodeConflict)
	if ts.store.users.byID[user.ID].PasswordHash != "hash:password123" {
		t.Fatal("conflicting update must not change the password")
	}
	if len(ts.store.sessions.byID) != 2 {
		t.Fatalf("sessions = %d, want 2", len(ts.store.sessions.byID))
	}
	if _, ok := ts.store.sessions.byID[other.ID]; !ok {
		t.Fatal("conflicting update must keep other sessions")
	}
	if !ts.auditor.has("password_changed", ports.AuditOutcomeFailure, "concurrent_update") {
		t.Fatalf("audit events = %+v", ts.auditor.events)
	}
}
