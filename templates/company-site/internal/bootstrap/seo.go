package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/modules/access"
	"github.com/Night565/backend_kit/modules/catalog"
	"github.com/Night565/backend_kit/modules/content"
	"github.com/Night565/backend_kit/modules/seo"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func NewSEOModule(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, clk clock.Clock, accessModule *access.Module, contentModule *content.Module, catalogModule *catalog.Module) (*seo.Module, error) {
	if clk == nil {
		clk = clock.New()
	}

	static, err := sitemapEntries(cfg.SEO.Sitemap.Static)
	if err != nil {
		return nil, fmt.Errorf("seo sitemap: %w", err)
	}

	var sources []seo.SitemapSource
	if contentModule != nil {
		pagePrefix, err := normalizePublicPrefix(cfg.SEO.Sitemap.Content.PagePrefix, "/")
		if err != nil {
			return nil, fmt.Errorf("seo content page prefix: %w", err)
		}
		articlePrefix, err := normalizePublicPrefix(cfg.SEO.Sitemap.Content.ArticlePrefix, "/news/")
		if err != nil {
			return nil, fmt.Errorf("seo content article prefix: %w", err)
		}
		sources = append(sources, &contentSitemapSource{
			module:        contentModule,
			pagePrefix:    pagePrefix,
			articlePrefix: articlePrefix,
		})
	}
	if catalogModule != nil {
		productPrefix, err := normalizePublicPrefix(cfg.SEO.Sitemap.Catalog.ProductPrefix, "/catalog/")
		if err != nil {
			return nil, fmt.Errorf("seo catalog product prefix: %w", err)
		}
		categoryPrefix, err := normalizePublicPrefix(cfg.SEO.Sitemap.Catalog.CategoryPrefix, "/catalog/c/")
		if err != nil {
			return nil, fmt.Errorf("seo catalog category prefix: %w", err)
		}
		sources = append(sources, &catalogSitemapSource{
			module:         catalogModule,
			productPrefix:  productPrefix,
			categoryPrefix: categoryPrefix,
		})
	}

	module, err := seo.New(seo.Config{
		DB:            pool,
		Logger:        log,
		Clock:         clk,
		Access:        accessModule,
		SiteURL:       cfg.SEO.SiteURL,
		StaticSitemap: static,
		Sources:       sources,
		Sitemap: seo.SitemapConfig{
			CacheTTL:   cfg.SEO.Sitemap.CacheTTL,
			StaleTTL:   cfg.SEO.Sitemap.StaleTTL,
			MaxEntries: cfg.SEO.Sitemap.MaxEntries,
		},
		Robots: seo.RobotsConfig{
			DisallowAll: cfg.SEO.Robots.DisallowAll || cfg.App.Env != "production",
			UserAgent:   cfg.SEO.Robots.UserAgent,
			Allow:       cfg.SEO.Robots.Allow,
			Disallow:    cfg.SEO.Robots.Disallow,
			CrawlDelay:  cfg.SEO.Robots.CrawlDelay,
			Host:        cfg.SEO.Robots.Host,
		},
		CSRF: seo.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
			Secure:  cfg.Auth.Cookie.Secure,
			Domain:  cfg.Auth.Cookie.Domain,
		},
		MaxBodyBytes:   cfg.SEO.MaxBodyBytes,
		RobotsCacheTTL: cfg.SEO.RobotsCacheTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("seo module: %w", err)
	}
	return module, nil
}

type contentSitemapSource struct {
	module        *content.Module
	pagePrefix    string
	articlePrefix string
}

func (s *contentSitemapSource) SitemapEntries(ctx context.Context) ([]seo.SitemapEntry, error) {
	entries := make([]seo.SitemapEntry, 0)
	seenCursors := make(map[string]struct{})
	cursor := ""
	for {
		page, err := s.module.PublishedRefs(ctx, cursor, 500)
		if err != nil {
			return nil, fmt.Errorf("published refs: %w", err)
		}
		for _, ref := range page.Refs {
			if ref.NoIndex {
				continue
			}
			prefix := s.pagePrefix
			if ref.Type == "article" {
				prefix = s.articlePrefix
			}
			path, err := joinPublicPath(prefix, ref.Slug)
			if err != nil {
				return nil, err
			}
			entries = append(entries, seo.SitemapEntry{
				Path:         path,
				LastModified: ref.PublishedAt,
			})
		}
		if page.NextCursor == "" {
			return entries, nil
		}
		if _, exists := seenCursors[page.NextCursor]; exists {
			return nil, fmt.Errorf("published refs cursor did not advance")
		}
		seenCursors[page.NextCursor] = struct{}{}
		cursor = page.NextCursor
	}
}

type catalogSitemapSource struct {
	module         *catalog.Module
	productPrefix  string
	categoryPrefix string
}

func (s *catalogSitemapSource) SitemapEntries(ctx context.Context) ([]seo.SitemapEntry, error) {
	entries := make([]seo.SitemapEntry, 0)
	seenCursors := make(map[string]struct{})
	cursor := ""
	for {
		page, err := s.module.SitemapRefs(ctx, cursor, 500)
		if err != nil {
			return nil, fmt.Errorf("catalog sitemap refs: %w", err)
		}
		for _, ref := range page.Refs {
			if ref.NoIndex {
				continue
			}
			prefix := s.productPrefix
			if ref.Kind == catalog.SitemapKindCategory {
				prefix = s.categoryPrefix
			}
			path, err := joinPublicPath(prefix, ref.Slug)
			if err != nil {
				return nil, err
			}
			entries = append(entries, seo.SitemapEntry{
				Path:         path,
				LastModified: ref.UpdatedAt,
			})
		}
		if page.NextCursor == "" {
			return entries, nil
		}
		if _, exists := seenCursors[page.NextCursor]; exists {
			return nil, fmt.Errorf("catalog sitemap cursor did not advance")
		}
		seenCursors[page.NextCursor] = struct{}{}
		cursor = page.NextCursor
	}
}

func sitemapEntries(values []appconfig.SEOStaticURL) ([]seo.SitemapEntry, error) {
	entries := make([]seo.SitemapEntry, 0, len(values))
	for _, value := range values {
		var lastModified time.Time
		if raw := strings.TrimSpace(value.LastModified); raw != "" {
			parsed, err := parseSitemapTime(raw)
			if err != nil {
				return nil, fmt.Errorf("last_modified %q: %w", value.Path, err)
			}
			lastModified = parsed
		}
		entries = append(entries, seo.SitemapEntry{
			Path:         value.Path,
			LastModified: lastModified,
			ChangeFreq:   value.ChangeFreq,
			Priority:     value.Priority,
		})
	}
	return entries, nil
}

func parseSitemapTime(value string) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed, nil
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return parsed, nil
	}
	return time.Time{}, fmt.Errorf("expected RFC3339 or YYYY-MM-DD")
}

func normalizePublicPrefix(value, fallback string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") {
		return "", fmt.Errorf("path prefix must start with a single '/'")
	}
	if strings.ContainsAny(value, "?#") {
		return "", fmt.Errorf("path prefix must not contain query or fragment")
	}
	return strings.TrimSuffix(value, "/") + "/", nil
}

func joinPublicPath(prefix, slug string) (string, error) {
	if strings.TrimSpace(slug) == "" {
		return "", fmt.Errorf("sitemap slug must not be empty")
	}
	if prefix == "/" {
		return "/" + slug, nil
	}
	return prefix + slug, nil
}
