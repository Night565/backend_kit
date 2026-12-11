package content

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/auth"
)

const (
	DefaultMaxBodyBytes      = 512 << 10
	DefaultMaxContentBytes   = 256 << 10
	DefaultRevisionsPerEntry = 50
)

type Authorizer interface {
	Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
	Require(permission string) func(http.Handler) http.Handler
}

type EventPublisher interface {
	Publish(ctx context.Context, event events.Event) error
}

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
}

type Config struct {
	DB        *pgxpool.Pool
	Logger    *slog.Logger
	Clock     clock.Clock
	Access    Authorizer
	Publisher EventPublisher

	CSRF              CSRFConfig
	MaxBodyBytes      int64
	MaxContentBytes   int
	RevisionsPerEntry int
	ArchivedRetention time.Duration

	Auditor Auditor
}

type CleanupConfig struct {
	DB                *pgxpool.Pool
	Logger            *slog.Logger
	Clock             clock.Clock
	RevisionsPerEntry int
	ArchivedRetention time.Duration
}

type CleanupOptions struct {
	Batch             int
	RevisionsPerEntry int
	ArchivedRetention time.Duration
}

type CleanupResult struct {
	Revisions int
	Archived  int
}
