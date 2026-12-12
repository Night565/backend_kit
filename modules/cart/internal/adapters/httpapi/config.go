package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/cart/internal/application"
)

type Service interface {
	Get(ctx context.Context, identity application.Identity) (application.Session, error)
	Add(ctx context.Context, in application.AddInput) (application.Session, error)
	Update(ctx context.Context, in application.UpdateInput) (application.Session, error)
	Remove(ctx context.Context, in application.RemoveInput) (application.Session, error)
	Clear(ctx context.Context, identity application.Identity) (application.Session, error)
}

type IdentityFunc func(context.Context) (auth.Identity, bool)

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
	Service            Service
	Identity           IdentityFunc
	CSRF               CSRFConfig
	Cookie             CookieConfig
	RateLimit          RateLimitConfig
	MaxBodyBytes       int64
	MaxItems           int
	MaxQuantityPerLine int
}

func (c Config) validate() error {
	if c.Service == nil {
		return fmt.Errorf("httpapi: service is required")
	}
	if c.MaxBodyBytes <= 0 {
		return fmt.Errorf("httpapi: max body bytes must be positive")
	}
	if c.MaxItems <= 0 {
		return fmt.Errorf("httpapi: max items must be positive")
	}
	if c.MaxQuantityPerLine <= 0 {
		return fmt.Errorf("httpapi: max quantity per line must be positive")
	}
	if c.Cookie.MaxAge <= 0 {
		return fmt.Errorf("httpapi: cookie max age must be positive")
	}
	return nil
}

var _ Service = (*application.Service)(nil)
