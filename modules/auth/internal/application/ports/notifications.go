package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type PasswordResetEvent struct {
	UserID    uuid.UUID
	Email     string
	Token     string
	ExpiresAt time.Time
}

type PasswordResetNotifier interface {
	PasswordResetRequested(ctx context.Context, event PasswordResetEvent) error
}
