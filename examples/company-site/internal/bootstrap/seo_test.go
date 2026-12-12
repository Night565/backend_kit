package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
)

func TestNewSEOModule(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.Auth.CSRF.Disable = true
	cfg.SEO.SiteURL = "https://example.com"
	cfg.SEO.Sitemap.Static = []appconfig.SEOStaticURL{{Path: "/", LastModified: "2026-12-11", ChangeFreq: "daily", Priority: 1}}
	cfg.SEO.Robots.DisallowAll = true

	pool := lazyPool(t)
	clk := clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	accessModule, err := NewAccessModule(cfg, logger.Nop(), pool, clk)
	if err != nil {
		t.Fatalf("NewAccessModule: %v", err)
	}

	module, err := NewSEOModule(cfg, logger.Nop(), pool, clk, accessModule, nil, nil)
	if err != nil {
		t.Fatalf("NewSEOModule: %v", err)
	}
	if module.Handler() == nil || module.SitemapHandler() == nil || module.RobotsHandler() == nil {
		t.Fatal("handlers must not be nil")
	}

	sitemap := httptest.NewRecorder()
	module.SitemapHandler().ServeHTTP(sitemap, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
	if sitemap.Code != http.StatusOK {
		t.Fatalf("sitemap status = %d, body = %s", sitemap.Code, sitemap.Body.String())
	}
}

func TestSitemapHelpers(t *testing.T) {
	if _, err := sitemapEntries([]appconfig.SEOStaticURL{{Path: "/", LastModified: "not-a-date"}}); err == nil {
		t.Fatal("expected an invalid date error")
	}
	entries, err := sitemapEntries([]appconfig.SEOStaticURL{{Path: "/", LastModified: "2026-12-11T12:00:00Z"}})
	if err != nil {
		t.Fatalf("sitemapEntries: %v", err)
	}
	if len(entries) != 1 || entries[0].LastModified.IsZero() {
		t.Fatalf("entries = %+v", entries)
	}

	prefix, err := normalizePublicPrefix("/news", "/news/")
	if err != nil || prefix != "/news/" {
		t.Fatalf("normalizePublicPrefix = %q, %v", prefix, err)
	}
	if _, err := normalizePublicPrefix("news", "/news/"); err == nil {
		t.Fatal("expected an invalid prefix error")
	}
	path, err := joinPublicPath("/news/", "first")
	if err != nil || path != "/news/first" {
		t.Fatalf("joinPublicPath = %q, %v", path, err)
	}
	if _, err := joinPublicPath("/news/", ""); err == nil {
		t.Fatal("expected an empty slug error")
	}
}
