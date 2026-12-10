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

func TestAuthenticateTouchesSession(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))

	result, err := ts.service.Authenticate(context.Background(), "token-1")
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if result.User.ID != user.ID {
		t.Fatalf("user ID = %v, want %v", result.User.ID, user.ID)
	}
	if result.Session.LastUsedAt == nil || !result.Session.LastUsedAt.Equal(ts.now) {
		t.Fatalf("last used at = %v, want %v", result.Session.LastUsedAt, ts.now)
	}
	if ts.store.sessions.touchCalls != 1 {
		t.Fatalf("Touch calls = %d, want 1", ts.store.sessions.touchCalls)
	}
}

func TestAuthenticateSkipsRecentTouch(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	recent := ts.now.Add(-30 * time.Second)
	ts.addSession(user.ID, "token-1", ts.now, &recent, ts.now.Add(time.Hour))

	if _, err := ts.service.Authenticate(context.Background(), "token-1"); err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if ts.store.sessions.touchCalls != 0 {
		t.Fatalf("Touch calls = %d, want 0", ts.store.sessions.touchCalls)
	}
}

func TestAuthenticateEmptyToken(t *testing.T) {
	ts := newTestService(t, false)

	_, err := ts.service.Authenticate(context.Background(), "  ")
	requireCode(t, err, apperrors.CodeUnauthorized)
}

func TestAuthenticateUnknownToken(t *testing.T) {
	ts := newTestService(t, false)

	_, err := ts.service.Authenticate(context.Background(), "missing")
	requireCode(t, err, apperrors.CodeUnauthorized)
}

func TestAuthenticateExpiredSessionDeletesIt(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.addSession(user.ID, "token-1", ts.now.Add(-2*time.Hour), nil, ts.now.Add(-time.Second))

	_, err := ts.service.Authenticate(context.Background(), "token-1")
	requireCode(t, err, apperrors.CodeUnauthorized)
	if len(ts.store.sessions.byID) != 0 {
		t.Fatal("expired session must be deleted")
	}
}

func TestAuthenticateOrphanSession(t *testing.T) {
	ts := newTestService(t, false)
	ts.addSession(uuid.New(), "token-1", ts.now, nil, ts.now.Add(time.Hour))

	_, err := ts.service.Authenticate(context.Background(), "token-1")
	requireCode(t, err, apperrors.CodeUnauthorized)
}

func TestAuthenticateStorageError(t *testing.T) {
	ts := newTestService(t, false)
	ts.store.sessions.byTokenErr = stderrors.New("select failed")

	_, err := ts.service.Authenticate(context.Background(), "token-1")
	requireCode(t, err, apperrors.CodeInternal)
}

func TestAuthenticateTouchError(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))
	ts.store.sessions.touchErr = stderrors.New("update failed")

	_, err := ts.service.Authenticate(context.Background(), "token-1")
	requireCode(t, err, apperrors.CodeInternal)
}

func TestAuthenticateIdleSessionDeletesIt(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	created := ts.now.Add(-DefaultIdleTTL - time.Minute)
	ts.addSession(user.ID, "token-1", created, nil, ts.now.Add(time.Hour))

	_, err := ts.service.Authenticate(context.Background(), "token-1")
	requireCode(t, err, apperrors.CodeUnauthorized)
	if len(ts.store.sessions.byID) != 0 {
		t.Fatal("idle session must be deleted")
	}
}

func TestAuthenticateDisabledUserDeletesSession(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))
	stored := ts.store.users.byID[user.ID]
	stored.Status = domain.UserStatusDisabled
	ts.store.users.byID[user.ID] = stored

	_, err := ts.service.Authenticate(context.Background(), "token-1")
	requireCode(t, err, apperrors.CodeUnauthorized)
	if len(ts.store.sessions.byID) != 0 {
		t.Fatal("session of disabled user must be deleted")
	}
}
