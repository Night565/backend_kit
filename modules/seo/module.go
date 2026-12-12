package seo

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/seo/internal/adapters/audit"
	"github.com/Night565/backend_kit/modules/seo/internal/adapters/httpapi"
	"github.com/Night565/backend_kit/modules/seo/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/seo/internal/application"
	"github.com/Night565/backend_kit/modules/seo/internal/application/ports"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

type Module struct {
	service *application.Service
	handler *httpapi.Handler
	log     *slog.Logger
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("seo: database pool is required")
	}
	if cfg.Access == nil {
		return nil, fmt.Errorf("seo: authorizer is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}

	siteURL, err := domain.NormalizeSiteURL(cfg.SiteURL)
	if err != nil {
		return nil, fmt.Errorf("seo: invalid site URL: %w", err)
	}
	if cfg.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("seo: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if cfg.RobotsCacheTTL < 0 {
		return nil, fmt.Errorf("seo: robots cache ttl must not be negative")
	}
	if cfg.RobotsCacheTTL == 0 {
		cfg.RobotsCacheTTL = DefaultRobotsCacheTTL
	}
	if cfg.Sitemap.CacheTTL < 0 {
		return nil, fmt.Errorf("seo: sitemap cache ttl must not be negative")
	}
	if cfg.Sitemap.CacheTTL == 0 {
		cfg.Sitemap.CacheTTL = DefaultSitemapCacheTTL
	}
	if cfg.Sitemap.StaleTTL < 0 {
		return nil, fmt.Errorf("seo: sitemap stale ttl must not be negative")
	}
	if cfg.Sitemap.StaleTTL == 0 {
		cfg.Sitemap.StaleTTL = DefaultSitemapStaleTTL
	}
	if cfg.Sitemap.MaxEntries < 0 {
		return nil, fmt.Errorf("seo: sitemap max entries must not be negative")
	}
	if cfg.Sitemap.MaxEntries == 0 {
		cfg.Sitemap.MaxEntries = DefaultSitemapMaxEntries
	}
	if cfg.Sitemap.MaxEntries > domain.MaxSitemapEntries {
		return nil, fmt.Errorf("seo: sitemap max entries must not exceed %d", domain.MaxSitemapEntries)
	}

	robots, err := domain.NormalizeRobots(cfg.Robots, siteURL+"/sitemap.xml")
	if err != nil {
		return nil, fmt.Errorf("seo: invalid robots config: %w", err)
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("seo: %w", err)
	}

	auditor := ports.Auditor(audit.New(cfg.Logger))
	if cfg.Auditor != nil {
		auditor = publicAuditor{auditor: cfg.Auditor}
	}

	sources := make([]ports.SitemapSource, 0, len(cfg.Sources))
	for _, source := range cfg.Sources {
		if source == nil {
			return nil, fmt.Errorf("seo: sitemap source must not be nil")
		}
		sources = append(sources, source)
	}

	service, err := application.New(application.Config{
		Store:             store,
		Clock:             cfg.Clock,
		Logger:            cfg.Logger,
		Auditor:           auditor,
		SiteURL:           siteURL,
		StaticSitemap:     cfg.StaticSitemap,
		Sources:           sources,
		SitemapCacheTTL:   cfg.Sitemap.CacheTTL,
		SitemapStaleTTL:   cfg.Sitemap.StaleTTL,
		SitemapMaxEntries: cfg.Sitemap.MaxEntries,
		Robots:            robots,
	})
	if err != nil {
		return nil, fmt.Errorf("seo: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service: service,
		Access:  cfg.Access,
		CSRF: httpapi.CSRFConfig{
			Disable:    cfg.CSRF.Disable,
			CookieName: cfg.CSRF.CookieName,
			HeaderName: cfg.CSRF.HeaderName,
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			MaxAge:     cfg.CSRF.MaxAge,
		},
		MaxBodyBytes:    cfg.MaxBodyBytes,
		SitemapCacheTTL: cfg.Sitemap.CacheTTL,
		RobotsCacheTTL:  cfg.RobotsCacheTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("seo: %w", err)
	}

	return &Module{
		service: service,
		handler: handler,
		log:     cfg.Logger,
	}, nil
}

func (m *Module) Handler() http.Handler {
	return m.handler
}

func (m *Module) SitemapHandler() http.Handler {
	return m.handler.SitemapHandler()
}

func (m *Module) RobotsHandler() http.Handler {
	return m.handler.RobotsHandler()
}

func (m *Module) LookupRedirect(ctx context.Context, path string) (ResolvedRedirect, bool, error) {
	resolved, found, err := m.service.ResolveRedirect(ctx, path)
	if err != nil {
		return ResolvedRedirect{}, false, err
	}
	if !found {
		return ResolvedRedirect{}, false, nil
	}
	return ResolvedRedirect{
		Location:   resolved.Location,
		StatusCode: resolved.Redirect.StatusCode,
	}, true, nil
}

func (m *Module) RedirectMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		if skipRedirectPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		resolved, found, err := m.service.ResolveRedirect(r.Context(), r.URL.Path)
		if err != nil {
			log := logger.FromContext(r.Context())
			if log == slog.Default() {
				log = m.log
			}
			log.ErrorContext(r.Context(), "seo redirect lookup failed", "error", err)
			next.ServeHTTP(w, r)
			return
		}
		if !found {
			next.ServeHTTP(w, r)
			return
		}

		location := appendQuery(resolved.Location, r.URL.RawQuery)
		w.Header().Set("Location", location)
		if resolved.Redirect.Permanent() {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		} else {
			w.Header().Set("Cache-Control", "no-store")
		}
		w.WriteHeader(resolved.Redirect.StatusCode)
	})
}

func skipRedirectPath(path string) bool {
	switch {
	case strings.HasPrefix(path, "/api/"), strings.HasPrefix(path, "/health/"),
		strings.HasPrefix(path, "/.well-known/"):
		return true
	case path == "/metrics", path == "/openapi.yaml", path == "/robots.txt", path == "/sitemap.xml":
		return true
	case strings.HasPrefix(path, "/sitemap-") && strings.HasSuffix(path, ".xml"):
		return true
	default:
		return false
	}
}

func appendQuery(location, rawQuery string) string {
	if rawQuery == "" || strings.Contains(location, "?") {
		return location
	}
	if index := strings.Index(location, "#"); index >= 0 {
		return location[:index] + "?" + rawQuery + location[index:]
	}
	return location + "?" + rawQuery
}

type publicAuditor struct {
	auditor Auditor
}

func (a publicAuditor) Record(ctx context.Context, event ports.AuditEvent) {
	a.auditor.Record(ctx, AuditEvent{
		Action:     event.Action,
		Outcome:    event.Outcome,
		ActorID:    event.ActorID,
		RedirectID: event.RedirectID,
		Version:    event.Version,
	})
}
