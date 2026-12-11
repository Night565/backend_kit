package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/content/internal/application"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

type Service interface {
	CreateEntry(ctx context.Context, in application.CreateEntryInput) (domain.Entry, error)
	UpdateEntry(ctx context.Context, in application.UpdateEntryInput) (domain.Entry, error)
	GetEntry(ctx context.Context, entryType domain.EntryType, id uuid.UUID) (domain.Entry, error)
	ListEntries(ctx context.Context, in application.ListEntriesInput) (application.ListEntriesResult, error)
	PublishEntry(ctx context.Context, in application.PublishEntryInput) (domain.Entry, error)
	UnpublishEntry(ctx context.Context, in application.UnpublishEntryInput) (domain.Entry, error)
	ArchiveEntry(ctx context.Context, in application.ArchiveEntryInput) error
	UnarchiveEntry(ctx context.Context, in application.UnarchiveEntryInput) (domain.Entry, error)
	ListPublished(ctx context.Context, in application.ListPublishedInput) (application.ListPublishedResult, error)
	GetPublished(ctx context.Context, entryType domain.EntryType, slug string) (domain.PublishedEntry, error)
	ListRevisions(ctx context.Context, in application.ListRevisionsInput) (application.ListRevisionsResult, error)
	GetRevision(ctx context.Context, entryType domain.EntryType, entryID, revisionID uuid.UUID) (domain.Revision, error)
	RestoreRevision(ctx context.Context, in application.RestoreRevisionInput) (domain.Entry, error)
}

type Authorizer interface {
	Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
	Require(permission string) func(http.Handler) http.Handler
}

type IdentityFunc func(context.Context) (auth.Identity, bool)

type Config struct {
	Service      Service
	Access       Authorizer
	Identity     IdentityFunc
	Clock        clock.Clock
	CSRF         CSRFConfig
	MaxBodyBytes int64
}

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
}

var _ Service = (*application.Service)(nil)

func (c Config) validate() error {
	if c.Service == nil {
		return fmt.Errorf("httpapi: service is required")
	}
	if c.Access == nil {
		return fmt.Errorf("httpapi: authorizer is required")
	}
	if c.MaxBodyBytes <= 0 {
		return fmt.Errorf("httpapi: max body bytes must be positive")
	}
	return nil
}
