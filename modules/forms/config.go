package forms

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
)

const (
	DefaultMaxBodyBytes       = 256 << 10
	DefaultPublicMaxBodyBytes = 64 << 10
	DefaultMaxDataBytes       = 64 << 10
	DefaultSubmitPerMinute    = 5
	DefaultSubmitBurst        = 5
	DefaultSpamRetention      = 30 * 24 * time.Hour
	DefaultDeletedRetention   = 7 * 24 * time.Hour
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

type RateLimitRule struct {
	PerMinute int
	Burst     int
}

type RateLimitConfig struct {
	Disable        bool
	FailClosed     bool
	Limiter        httpx.RateLimiter
	LimiterFactory httpx.RateLimiterFactory
	Submit         RateLimitRule
}

type Config struct {
	DB        *pgxpool.Pool
	Logger    *slog.Logger
	Clock     clock.Clock
	Access    Authorizer
	Publisher EventPublisher

	CSRF               CSRFConfig
	RateLimit          RateLimitConfig
	MaxBodyBytes       int64
	PublicMaxBodyBytes int64
	MaxDataBytes       int

	Retention        time.Duration
	SpamRetention    time.Duration
	DeletedRetention time.Duration

	Auditor Auditor
}

type CleanupConfig struct {
	DB               *pgxpool.Pool
	Logger           *slog.Logger
	Clock            clock.Clock
	Retention        time.Duration
	SpamRetention    time.Duration
	DeletedRetention time.Duration
}

type CleanupOptions struct {
	Batch            int
	Retention        time.Duration
	SpamRetention    time.Duration
	DeletedRetention time.Duration
}

type CleanupResult struct {
	Submissions int
	Spam        int
	Deleted     int
}
