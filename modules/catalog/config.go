package catalog

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

const (
	DefaultMaxBodyBytes          = 1 << 20
	DefaultMaxVariantsPerProduct = domain.DefaultMaxVariants
	DefaultMaxImagesPerProduct   = domain.DefaultMaxImages
	DefaultMaxAttributesBytes    = domain.DefaultMaxAttributesBytes
	DefaultMaxCategoryDepth      = domain.DefaultMaxCategoryDepth
	DefaultCurrency              = domain.DefaultCurrency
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
	Schema    Schema

	CSRF CSRFConfig

	MaxBodyBytes          int64
	Currency              string
	MaxVariantsPerProduct int
	MaxImagesPerProduct   int
	MaxAttributesBytes    int
	MaxCategoryDepth      int
	ArchivedRetention     time.Duration

	Auditor Auditor
}

type CleanupConfig struct {
	DB                *pgxpool.Pool
	Logger            *slog.Logger
	Clock             clock.Clock
	ArchivedRetention time.Duration
}

type CleanupOptions struct {
	Batch             int
	ArchivedRetention time.Duration
}

type CleanupResult struct {
	Products   int
	Categories int
}
