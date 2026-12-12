package seo

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/modules/auth"
)

const (
	DefaultMaxBodyBytes      = 64 << 10
	DefaultSitemapCacheTTL   = 5 * time.Minute
	DefaultSitemapStaleTTL   = time.Hour
	DefaultSitemapMaxEntries = 100_000
	DefaultRobotsCacheTTL    = time.Hour
)

type Authorizer interface {
	Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
	Require(permission string) func(http.Handler) http.Handler
}

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
}

type SitemapConfig struct {
	CacheTTL   time.Duration
	StaleTTL   time.Duration
	MaxEntries int
}

type Config struct {
	DB     *pgxpool.Pool
	Logger *slog.Logger
	Clock  clock.Clock
	Access Authorizer

	SiteURL       string
	StaticSitemap []SitemapEntry
	Sources       []SitemapSource
	Sitemap       SitemapConfig
	Robots        RobotsConfig

	CSRF           CSRFConfig
	MaxBodyBytes   int64
	RobotsCacheTTL time.Duration
	Auditor        Auditor
}
