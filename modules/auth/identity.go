package auth

import (
	"context"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth/internal/domain"
	"github.com/Night565/backend_kit/modules/auth/internal/identity"
)

type Identity struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	Role      Role
}

func IdentityFromContext(ctx context.Context) (Identity, bool) {
	current, ok := identity.From(ctx)
	if !ok {
		return Identity{}, false
	}
	return identityFromDomain(current.User, current.Session), true
}

func identityFromDomain(user domain.User, session domain.Session) Identity {
	return Identity{
		UserID:    user.ID,
		SessionID: session.ID,
		Role:      Role(user.Role),
	}
}
