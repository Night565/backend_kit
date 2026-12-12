package ports

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth/internal/domain"
	"github.com/Night565/backend_kit/modules/auth/internal/domain/values"
)

var (
	ErrNotFound = stderrors.New("not found")
	ErrConflict = stderrors.New("conflict")
)

type UserRepository interface {
	Create(ctx context.Context, user domain.User) error
	UpdatePassword(ctx context.Context, id uuid.UUID, oldHash, newHash string, updatedAt time.Time) (bool, error)
	ByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	ByEmail(ctx context.Context, email values.Email) (domain.User, error)
}

type SessionRepository interface {
	Create(ctx context.Context, session domain.Session) error
	ByTokenHash(ctx context.Context, hash []byte) (domain.Session, error)
	Touch(ctx context.Context, id uuid.UUID, at time.Time) error
	ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.Session, error)
	Delete(ctx context.Context, id uuid.UUID) error
	DeleteByTokenHash(ctx context.Context, hash []byte) error
	DeleteByUser(ctx context.Context, userID uuid.UUID) error
	DeleteOthers(ctx context.Context, userID uuid.UUID, keepID uuid.UUID) error
	DeleteOwned(ctx context.Context, id uuid.UUID, userID uuid.UUID) (bool, error)
	DeleteExcess(ctx context.Context, userID uuid.UUID, keep int) error
	PurgeExpired(ctx context.Context, before time.Time, limit int) (int, error)
}

type PasswordResetRepository interface {
	Create(ctx context.Context, reset domain.PasswordReset) error
	GetForUpdate(ctx context.Context, hash []byte) (domain.PasswordReset, error)
	MarkUsed(ctx context.Context, id uuid.UUID, at time.Time) (bool, error)
	InvalidateByUser(ctx context.Context, userID uuid.UUID, at time.Time) error
	Purge(ctx context.Context, before time.Time, limit int) (int, error)
}

type Store interface {
	Users() UserRepository
	Sessions() SessionRepository
	PasswordResets() PasswordResetRepository
	InTx(ctx context.Context, fn func(ctx context.Context, store Store) error) error
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) error
	NeedsRehash(hash string) bool
	DummyHash() string
}

type SessionTokens interface {
	Generate() (raw string, hash []byte, err error)
	Hash(raw string) []byte
}
