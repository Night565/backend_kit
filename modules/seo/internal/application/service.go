package application

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/seo/internal/application/ports"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

const (
	DefaultListLimit         = 20
	MaxListLimit             = 100
	DefaultSitemapCacheTTL   = 5 * time.Minute
	DefaultSitemapStaleTTL   = time.Hour
	DefaultSitemapMaxEntries = 100_000
)

type Config struct {
	Store   ports.Store
	Clock   clock.Clock
	Logger  *slog.Logger
	Auditor ports.Auditor

	SiteURL           string
	StaticSitemap     []domain.SitemapEntry
	Sources           []ports.SitemapSource
	SitemapCacheTTL   time.Duration
	SitemapStaleTTL   time.Duration
	SitemapMaxEntries int
	Robots            domain.Robots
}

type Service struct {
	store   ports.Store
	clock   clock.Clock
	log     *slog.Logger
	auditor ports.Auditor

	siteURL           string
	staticSitemap     []domain.SitemapEntry
	sources           []ports.SitemapSource
	sitemapCacheTTL   time.Duration
	sitemapStaleTTL   time.Duration
	sitemapMaxEntries int
	robots            []byte

	sitemapMu         sync.Mutex
	sitemapDoc        *SitemapDocument
	sitemapFreshUntil time.Time
	sitemapStaleUntil time.Time
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("seo: store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Auditor == nil {
		cfg.Auditor = ports.NoopAuditor{}
	}
	if cfg.SiteURL == "" {
		return nil, fmt.Errorf("seo: site URL is required")
	}
	if cfg.SitemapCacheTTL < 0 {
		return nil, fmt.Errorf("seo: sitemap cache ttl must not be negative")
	}
	if cfg.SitemapCacheTTL == 0 {
		cfg.SitemapCacheTTL = DefaultSitemapCacheTTL
	}
	if cfg.SitemapStaleTTL < 0 {
		return nil, fmt.Errorf("seo: sitemap stale ttl must not be negative")
	}
	if cfg.SitemapStaleTTL == 0 {
		cfg.SitemapStaleTTL = DefaultSitemapStaleTTL
	}
	if cfg.SitemapMaxEntries <= 0 {
		cfg.SitemapMaxEntries = DefaultSitemapMaxEntries
	}
	if cfg.SitemapMaxEntries > domain.MaxSitemapEntries {
		return nil, fmt.Errorf("seo: sitemap max entries must not exceed %d", domain.MaxSitemapEntries)
	}

	staticEntries := make([]domain.SitemapEntry, 0, len(cfg.StaticSitemap))
	for _, entry := range cfg.StaticSitemap {
		normalized, err := domain.NormalizeSitemapEntry(entry)
		if err != nil {
			return nil, fmt.Errorf("seo: static sitemap entry: %w", err)
		}
		staticEntries = append(staticEntries, normalized)
	}

	return &Service{
		store:             cfg.Store,
		clock:             cfg.Clock,
		log:               cfg.Logger,
		auditor:           cfg.Auditor,
		siteURL:           cfg.SiteURL,
		staticSitemap:     staticEntries,
		sources:           cfg.Sources,
		sitemapCacheTTL:   cfg.SitemapCacheTTL,
		sitemapStaleTTL:   cfg.SitemapStaleTTL,
		sitemapMaxEntries: cfg.SitemapMaxEntries,
		robots:            cfg.Robots.Body(),
	}, nil
}

func (s *Service) logger(ctx context.Context) *slog.Logger {
	if log := logger.FromContext(ctx); log != nil && log != slog.Default() {
		return log
	}
	return s.log
}
