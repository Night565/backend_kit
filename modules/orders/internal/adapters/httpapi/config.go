package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/orders/internal/application"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type Service interface {
	Quote(ctx context.Context, in application.QuoteInput) (application.Quote, error)
	Place(ctx context.Context, in application.PlaceInput) (domain.Order, error)
	List(ctx context.Context, in application.ListInput) (application.ListResult, error)
	Get(ctx context.Context, in application.GetInput) (domain.Order, error)
	Lookup(ctx context.Context, in application.LookupInput) (domain.Order, error)
	Cancel(ctx context.Context, in application.CancelInput) (domain.Order, error)
	AdminUpdate(ctx context.Context, in application.AdminUpdateInput) (domain.Order, error)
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
	Service    Service
	Access     Authorizer
	Identity   IdentityFunc
	GuestToken GuestTokenFunc

	CSRF             CSRFConfig
	RateLimit        RateLimitConfig
	IdempotencyStore httpx.IdempotencyStore
	IdempotencyTTL   time.Duration
	MaxBodyBytes     int64
}

func (c Config) validate() error {
	if c.Service == nil {
		return fmt.Errorf("httpapi: service is required")
	}
	if c.Access == nil {
		return fmt.Errorf("httpapi: authorizer is required")
	}
	if c.GuestToken == nil {
		return fmt.Errorf("httpapi: guest token resolver is required")
	}
	if c.IdempotencyStore == nil {
		return fmt.Errorf("httpapi: idempotency store is required")
	}
	if c.IdempotencyTTL <= 0 {
		return fmt.Errorf("httpapi: idempotency ttl must be positive")
	}
	if c.MaxBodyBytes <= 0 {
		return fmt.Errorf("httpapi: max body bytes must be positive")
	}
	return nil
}

var _ Service = (*application.Service)(nil)
