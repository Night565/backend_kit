package seo

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth"
)

type fakeAuthorizer struct{}

func (fakeAuthorizer) Can(context.Context, auth.Identity, string) (bool, error) {
	return true, nil
}

func (fakeAuthorizer) Require(string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func TestNewRequiresDependencies(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "missing database", mutate: func(cfg *Config) { cfg.DB = nil }},
		{name: "missing authorizer", mutate: func(cfg *Config) { cfg.Access = nil }},
		{name: "missing site URL", mutate: func(cfg *Config) { cfg.SiteURL = "" }},
		{name: "invalid site URL", mutate: func(cfg *Config) { cfg.SiteURL = "https://example.com/path" }},
		{name: "negative body limit", mutate: func(cfg *Config) { cfg.MaxBodyBytes = -1 }},
		{name: "negative cache ttl", mutate: func(cfg *Config) { cfg.Sitemap.CacheTTL = -time.Second }},
		{name: "negative stale ttl", mutate: func(cfg *Config) { cfg.Sitemap.StaleTTL = -time.Second }},
		{name: "too many sitemap entries", mutate: func(cfg *Config) { cfg.Sitemap.MaxEntries = 1_000_000 }},
		{name: "invalid robots", mutate: func(cfg *Config) { cfg.Robots.Disallow = []string{"admin"} }},
		{name: "nil source", mutate: func(cfg *Config) { cfg.Sources = []SitemapSource{nil} }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := baseConfig(t)
			test.mutate(&cfg)
			if _, err := New(cfg); err == nil {
				t.Fatal("expected a configuration error")
			}
		})
	}
}

func TestNewBuildsHandlers(t *testing.T) {
	module, err := New(baseConfig(t))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if module.Handler() == nil || module.SitemapHandler() == nil || module.RobotsHandler() == nil {
		t.Fatal("handlers must not be nil")
	}
}

func TestSitemapAndRobotsHandlers(t *testing.T) {
	cfg := baseConfig(t)
	cfg.StaticSitemap = []SitemapEntry{{Path: "/", ChangeFreq: "daily", Priority: 1}}
	module, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	sitemap := httptest.NewRecorder()
	module.SitemapHandler().ServeHTTP(sitemap, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
	if sitemap.Code != http.StatusOK {
		t.Fatalf("sitemap status = %d, body = %s", sitemap.Code, sitemap.Body.String())
	}
	if !strings.Contains(sitemap.Body.String(), "<loc>https://example.com/</loc>") {
		t.Fatalf("sitemap body = %s", sitemap.Body.String())
	}

	robots := httptest.NewRecorder()
	module.RobotsHandler().ServeHTTP(robots, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
	if robots.Code != http.StatusOK || !strings.Contains(robots.Body.String(), "User-agent: *") {
		t.Fatalf("robots = %d %s", robots.Code, robots.Body.String())
	}
}

func TestMigrationsContainsSeoFiles(t *testing.T) {
	entries, err := fs.ReadDir(Migrations(), ".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	found := false
	for _, entry := range entries {
		if entry.Name() == "06001_seo_redirects.sql" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("seo migration not found: %v", entries)
	}
}

func TestPermissionAndAuditConstants(t *testing.T) {
	if PermissionRedirectRead != "seo.redirect.read" || PermissionRedirectManage != "seo.redirect.manage" {
		t.Fatalf("unexpected permissions")
	}
	if AuditActionRedirectCreated != "seo.redirect.created" || AuditActionRedirectDeleted != "seo.redirect.deleted" {
		t.Fatalf("unexpected audit actions")
	}
	if MatchTypeExact != "exact" || MatchTypePrefix != "prefix" {
		t.Fatalf("unexpected match types")
	}
}

func TestRedirectMiddlewareHelpers(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{path: "/api/v1/content", want: true},
		{path: "/health/live", want: true},
		{path: "/metrics", want: true},
		{path: "/sitemap.xml", want: true},
		{path: "/sitemap-1.xml", want: true},
		{path: "/robots.txt", want: true},
		{path: "/about", want: false},
	}
	for _, test := range tests {
		if got := skipRedirectPath(test.path); got != test.want {
			t.Fatalf("skipRedirectPath(%q) = %v, want %v", test.path, got, test.want)
		}
	}

	queryTests := []struct {
		location string
		query    string
		want     string
	}{
		{location: "/new", query: "a=1", want: "/new?a=1"},
		{location: "/new?x=1", query: "a=1", want: "/new?x=1"},
		{location: "/new#top", query: "a=1", want: "/new?a=1#top"},
		{location: "/new", query: "", want: "/new"},
	}
	for _, test := range queryTests {
		if got := appendQuery(test.location, test.query); got != test.want {
			t.Fatalf("appendQuery(%q, %q) = %q, want %q", test.location, test.query, got, test.want)
		}
	}
}

func baseConfig(t *testing.T) Config {
	t.Helper()
	return Config{
		DB:           lazyPool(t),
		Access:       fakeAuthorizer{},
		Logger:       logger.Nop(),
		Clock:        clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)),
		SiteURL:      "https://example.com",
		CSRF:         CSRFConfig{Disable: true},
		MaxBodyBytes: 4096,
		Robots:       RobotsConfig{DisallowAll: true},
	}
}

func lazyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://user:pass@127.0.0.1:1/db?sslmode=disable")
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
