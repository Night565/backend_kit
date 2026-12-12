package ports

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

var (
	ErrNotFound      = stderrors.New("not found")
	ErrConflict      = stderrors.New("conflict")
	ErrRedirectTaken = stderrors.New("redirect already exists")
)

type RedirectCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type RedirectListFilter struct {
	Limit     int
	Cursor    RedirectCursor
	Query     string
	Enabled   *bool
	MatchType *domain.MatchType
}

type RedirectRepository interface {
	Insert(ctx context.Context, redirect domain.Redirect) error
	Get(ctx context.Context, id uuid.UUID) (domain.Redirect, error)
	List(ctx context.Context, filter RedirectListFilter) ([]domain.Redirect, error)
	Update(ctx context.Context, redirect domain.Redirect, expectedVersion int64) (domain.Redirect, error)
	Delete(ctx context.Context, id uuid.UUID, expectedVersion int64) error
	Resolve(ctx context.Context, candidates []string) (domain.Redirect, error)
}

type SitemapSource interface {
	SitemapEntries(ctx context.Context) ([]domain.SitemapEntry, error)
}

type Store interface {
	Redirects() RedirectRepository
}
