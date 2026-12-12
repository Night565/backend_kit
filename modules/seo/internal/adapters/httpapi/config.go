package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/seo/internal/application"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

type Service interface {
	CreateRedirect(ctx context.Context, in application.CreateRedirectInput) (domain.Redirect, error)
	UpdateRedirect(ctx context.Context, in application.UpdateRedirectInput) (domain.Redirect, error)
	DeleteRedirect(ctx context.Context, in application.DeleteRedirectInput) error
	GetRedirect(ctx context.Context, id uuid.UUID) (domain.Redirect, error)
	ListRedirects(ctx context.Context, in application.ListRedirectsInput) (application.ListRedirectsResult, error)
	ResolveRedirect(ctx context.Context, path string) (application.ResolvedRedirect, bool, error)
	Sitemap(ctx context.Context) (application.SitemapDocument, error)
	Robots() ([]byte, string)
}

type Authorizer interface {
	Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
	Require(permission string) func(http.Handler) http.Handler
}

type IdentityFunc func(context.Context) (auth.Identity, bool)

type Config struct {
	Service         Service
	Access          Authorizer
	Identity        IdentityFunc
	CSRF            CSRFConfig
	MaxBodyBytes    int64
	SitemapCacheTTL time.Duration
	RobotsCacheTTL  time.Duration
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
	if c.SitemapCacheTTL < 0 || c.RobotsCacheTTL < 0 {
		return fmt.Errorf("httpapi: cache ttl must not be negative")
	}
	return nil
}
