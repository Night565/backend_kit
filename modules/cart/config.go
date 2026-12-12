package cart

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

const (
	DefaultMaxBodyBytes       = 16 << 10
	DefaultMaxItems           = domain.DefaultMaxItems
	DefaultMaxQuantityPerLine = domain.DefaultMaxQuantityPerLine
	DefaultGuestRetention     = domain.DefaultGuestRetention
	DefaultEmptyRetention     = domain.DefaultEmptyRetention
	DefaultMutationPerMinute  = 60
	DefaultMutationBurst      = 20
)

type Catalog interface {
	Variants(ctx context.Context, ids []uuid.UUID) ([]Variant, error)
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

type CookieConfig struct {
	Name     string
	Domain   string
	Secure   bool
	SameSite http.SameSite
	MaxAge   time.Duration
}

type RateLimitRule struct {
	PerMinute int
	Burst     int
}

type RateLimitConfig struct {
	Disable        bool
	FailClosed     bool
	Limiter        httpx.RateLimiter
	LimiterFactory httpx.RateLimiterFactory
	Mutations      RateLimitRule
}

type Config struct {
	DB        *pgxpool.Pool
	Logger    *slog.Logger
	Clock     clock.Clock
	Catalog   Catalog
	Publisher EventPublisher
	Currency  string

	CSRF      CSRFConfig
	Cookie    CookieConfig
	RateLimit RateLimitConfig

	MaxBodyBytes       int64
	MaxItems           int
	MaxQuantityPerLine int
	GuestRetention     time.Duration
}

type CleanupConfig struct {
	DB             *pgxpool.Pool
	Logger         *slog.Logger
	Clock          clock.Clock
	EmptyRetention time.Duration
}

type CleanupOptions struct {
	Batch          int
	EmptyRetention time.Duration
}

type CleanupResult struct {
	Carts int
}
