package auth

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth/internal/domain"
	"github.com/Night565/backend_kit/modules/auth/internal/identity"
)

func TestIdentityFromContext(t *testing.T) {
	userID := uuid.MustParse("11111111-1111-7111-8111-111111111111")
	sessionID := uuid.MustParse("22222222-2222-7222-8222-222222222222")

	ctx := identity.With(context.Background(), identity.Identity{
		User:     domain.User{ID: userID, Role: domain.RoleAdmin},
		Session:  domain.Session{ID: sessionID},
		RawToken: "secret",
	})

	current, ok := IdentityFromContext(ctx)
	if !ok {
		t.Fatal("identity is missing")
	}
	if current.UserID != userID {
		t.Fatalf("user ID = %v, want %v", current.UserID, userID)
	}
	if current.SessionID != sessionID {
		t.Fatalf("session ID = %v, want %v", current.SessionID, sessionID)
	}
	if current.Role != RoleAdmin {
		t.Fatalf("role = %q, want %q", current.Role, RoleAdmin)
	}
}

func TestIdentityFromContextMissing(t *testing.T) {
	if _, ok := IdentityFromContext(context.Background()); ok {
		t.Fatal("identity must be missing")
	}
}
