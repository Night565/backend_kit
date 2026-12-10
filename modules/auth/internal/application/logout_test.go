package application

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

func TestLogout(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))

	if err := ts.service.Logout(context.Background(), "token-1"); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if len(ts.store.sessions.byID) != 0 {
		t.Fatal("session must be deleted")
	}
}

func TestLogoutEmptyToken(t *testing.T) {
	ts := newTestService(t, false)

	if err := ts.service.Logout(context.Background(), ""); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
}

func TestLogoutUnknownTokenIsIdempotent(t *testing.T) {
	ts := newTestService(t, false)

	if err := ts.service.Logout(context.Background(), "missing"); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
}

func TestLogoutStorageError(t *testing.T) {
	ts := newTestService(t, false)
	ts.store.sessions.deleteByTokenErr = stderrors.New("delete failed")

	err := ts.service.Logout(context.Background(), "token-1")
	requireCode(t, err, apperrors.CodeInternal)
}

func TestLogoutAll(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	other := ts.addUser("other@example.com", "password123", domain.RoleUser)
	ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))
	ts.addSession(user.ID, "token-2", ts.now, nil, ts.now.Add(time.Hour))
	ts.addSession(other.ID, "token-3", ts.now, nil, ts.now.Add(time.Hour))

	if err := ts.service.LogoutAll(context.Background(), user.ID); err != nil {
		t.Fatalf("LogoutAll() error = %v", err)
	}
	if len(ts.store.sessions.byID) != 1 {
		t.Fatalf("sessions = %d, want 1", len(ts.store.sessions.byID))
	}
	for _, session := range ts.store.sessions.byID {
		if session.UserID != other.ID {
			t.Fatal("LogoutAll must keep sessions of other users")
		}
	}
}

func TestLogoutAllStorageError(t *testing.T) {
	ts := newTestService(t, false)
	ts.store.sessions.deleteByUserErr = stderrors.New("delete failed")

	err := ts.service.LogoutAll(context.Background(), uuid.New())
	requireCode(t, err, apperrors.CodeInternal)
}
