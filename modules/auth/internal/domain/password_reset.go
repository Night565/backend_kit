package domain

import (
	"time"

	"github.com/google/uuid"
)

type PasswordReset struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash []byte
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
}

func (r PasswordReset) Active(now time.Time) bool {
	return r.UsedAt == nil && r.ExpiresAt.After(now)
}

func (r PasswordReset) Used() bool {
	return r.UsedAt != nil
}
