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

func TestListSessions(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	other := ts.addUser("other@example.com", "password123", domain.RoleUser)

	newest := ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))
	older := ts.addSession(user.ID, "token-2", ts.now.Add(-time.Hour), nil, ts.now.Add(time.Hour))
	ts.addSession(user.ID, "token-3", ts.now.Add(-2*time.Hour), nil, ts.now.Add(-time.Minute))
	ts.addSession(other.ID, "token-4", ts.now, nil, ts.now.Add(time.Hour))

	infos, err := ts.service.ListSessions(context.Background(), user.ID, newest.ID)
	if err != nil {
		t.Fatalf("ListSessions() error = %v", err)
	}
	if len(infos) != 2 {
		t.Fatalf("sessions = %d, want 2", len(infos))
	}
	if infos[0].ID != newest.ID || !infos[0].Current {
		t.Fatalf("first session = %+v, want current newest", infos[0])
	}
	if infos[1].ID != older.ID || infos[1].Current {
		t.Fatalf("second session = %+v, want older", infos[1])
	}
	if len(ts.store.sessions.byID) != 3 {
		t.Fatalf("inactive sessions were not deleted: %d", len(ts.store.sessions.byID))
	}
}

func TestLoginEnforcesMaxSessions(t *testing.T) {
	ts := newTestService(t, false, func(cfg *Config) { cfg.MaxSessions = 2 })
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	oldest := ts.addSession(user.ID, "token-oldest", ts.now.Add(-2*time.Hour), nil, ts.now.Add(time.Hour))
	older := ts.addSession(user.ID, "token-older", ts.now.Add(-time.Hour), nil, ts.now.Add(time.Hour))

	if _, err := ts.service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	if len(ts.store.sessions.byID) != 2 {
		t.Fatalf("sessions = %d, want 2", len(ts.store.sessions.byID))
	}
	if _, ok := ts.store.sessions.byID[oldest.ID]; ok {
		t.Fatal("oldest session must be removed")
	}
	if _, ok := ts.store.sessions.byID[older.ID]; !ok {
		t.Fatal("older session must be kept")
	}
}

func TestListSessionsStorageError(t *testing.T) {
	ts := newTestService(t, false)
	ts.store.sessions.listErr = stderrors.New("select failed")

	_, err := ts.service.ListSessions(context.Background(), uuid.New(), uuid.New())
	requireCode(t, err, apperrors.CodeInternal)
}

func TestRevokeSession(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	session := ts.addSession(user.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))

	if err := ts.service.RevokeSession(context.Background(), user.ID, session.ID); err != nil {
		t.Fatalf("RevokeSession() error = %v", err)
	}
	if len(ts.store.sessions.byID) != 0 {
		t.Fatal("session must be revoked")
	}
}

func TestRevokeSessionForeign(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	other := ts.addUser("other@example.com", "password123", domain.RoleUser)
	session := ts.addSession(other.ID, "token-1", ts.now, nil, ts.now.Add(time.Hour))

	err := ts.service.RevokeSession(context.Background(), user.ID, session.ID)
	requireCode(t, err, apperrors.CodeNotFound)
	if len(ts.store.sessions.byID) != 1 {
		t.Fatal("foreign session must not be revoked")
	}
}

func TestRevokeSessionUnknown(t *testing.T) {
	ts := newTestService(t, false)

	err := ts.service.RevokeSession(context.Background(), uuid.New(), uuid.New())
	requireCode(t, err, apperrors.CodeNotFound)
}

func TestRevokeSessionStorageError(t *testing.T) {
	ts := newTestService(t, false)
	ts.store.sessions.deleteOwnedErr = stderrors.New("delete failed")

	err := ts.service.RevokeSession(context.Background(), uuid.New(), uuid.New())
	requireCode(t, err, apperrors.CodeInternal)
}
