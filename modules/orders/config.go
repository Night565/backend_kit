package orders

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
)

const DefaultMaxBodyBytes = 32 << 10

type Catalog interface {
	Variants(ctx context.Context, ids []uuid.UUID) ([]Variant, error)
}

type Cart interface {
	CheckoutSnapshot(ctx context.Context, identity CartIdentity) (CartSnapshot, error)
	Checkout(ctx context.Context, tx database.DBTX, identity CartIdentity, expectedVersion int64) (CartCheckout, error)
}

type Authorizer interface {
	Require(permission string) func(http.Handler) http.Handler
}

type IdentityFunc func(context.Context) (auth.Identity, bool)

type GuestTokenFunc func(*http.Request) string

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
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
	Checkout       RateLimitRule
	Quote          RateLimitRule
	Lookup         RateLimitRule
}

type Config struct {
	DB     *pgxpool.Pool
	Logger *slog.Logger
	Clock  clock.Clock

	Cart       Cart
	Catalog    Catalog
	Access     Authorizer
	Publisher  EventPublisher
	Identity   IdentityFunc
	GuestToken GuestTokenFunc

	CSRF      CSRFConfig
	RateLimit RateLimitConfig

	IdempotencyStore httpx.IdempotencyStore
	IdempotencyTTL   time.Duration

	Currency       string
	DeliveryAmount int64
	MaxBodyBytes   int64
	MaxItems       int
}

type EventPublisher interface {
	Publish(ctx context.Context, event events.Event) error
}
