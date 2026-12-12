package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/media/internal/application"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

type Service interface {
	Upload(ctx context.Context, in application.UploadInput) (domain.Asset, error)
	Update(ctx context.Context, in application.UpdateInput) (domain.Asset, error)
	Delete(ctx context.Context, in application.DeleteInput) error
	List(ctx context.Context, in application.ListInput) (application.ListResult, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Asset, error)
	Open(ctx context.Context, key string) (io.ReadSeekCloser, error)
}

type Authorizer interface {
	Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
	Require(permission string) func(http.Handler) http.Handler
}

type IdentityFunc func(context.Context) (auth.Identity, bool)

type Config struct {
	Service        Service
	Access         Authorizer
	Identity       IdentityFunc
	PublicBaseURL  string
	CSRF           CSRFConfig
	RateLimit      RateLimitConfig
	MaxBodyBytes   int64
	MaxUploadBytes int64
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
	Limiter        httpx.RateLimiter
	LimiterFactory httpx.RateLimiterFactory
	Upload         RateLimitRule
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
	if c.MaxUploadBytes <= 0 {
		return fmt.Errorf("httpapi: max upload bytes must be positive")
	}
	if c.MaxBodyBytes < c.MaxUploadBytes {
		return fmt.Errorf("httpapi: max body bytes must cover max upload bytes")
	}
	return nil
}
