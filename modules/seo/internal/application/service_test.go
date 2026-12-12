package application

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/seo/internal/application/ports"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

func mustUUID(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid.NewV7: %v", err)
	}
	return id
}

func TestCreateRedirect(t *testing.T) {
	store := newFakeRedirectStore()
	service, _, auditor := newTestService(t, store)

	redirect, err := service.CreateRedirect(context.Background(), CreateRedirectInput{
		ActorID: mustUUID(t),
		Draft: domain.RedirectDraft{
			FromPath: "/old",
			ToPath:   "/new",
			Enabled:  true,
		},
	})
	if err != nil {
		t.Fatalf("CreateRedirect: %v", err)
	}
	if redirect.Version != 1 || !redirect.Enabled || redirect.StatusCode != 301 || redirect.MatchType != domain.MatchTypeExact {
		t.Fatalf("redirect = %+v", redirect)
	}
	if len(auditor.events) != 1 || auditor.events[0].Action != ports.ActionRedirectCreated {
		t.Fatalf("audit = %+v", auditor.events)
	}
}

func TestCreateRedirectValidationAndConflict(t *testing.T) {
	store := newFakeRedirectStore()
	service, _, _ := newTestService(t, store)
	actor := mustUUID(t)

	if _, err := service.CreateRedirect(context.Background(), CreateRedirectInput{
		ActorID: actor,
		Draft:   domain.RedirectDraft{FromPath: "old", ToPath: "/new"},
	}); !apperrors.IsCode(err, apperrors.CodeValidation) {
		t.Fatalf("validation error = %v", err)
	}

	draft := domain.RedirectDraft{FromPath: "/old", ToPath: "/new", Enabled: true}
	if _, err := service.CreateRedirect(context.Background(), CreateRedirectInput{ActorID: actor, Draft: draft}); err != nil {
		t.Fatalf("CreateRedirect: %v", err)
	}
	if _, err := service.CreateRedirect(context.Background(), CreateRedirectInput{ActorID: actor, Draft: draft}); !apperrors.IsCode(err, apperrors.CodeConflict) {
		t.Fatalf("conflict error = %v", err)
	}
}

func TestUpdateRedirectVersionConflict(t *testing.T) {
	store := newFakeRedirectStore()
	service, _, _ := newTestService(t, store)
	actor := mustUUID(t)

	redirect, err := service.CreateRedirect(context.Background(), CreateRedirectInput{
		ActorID: actor,
		Draft:   domain.RedirectDraft{FromPath: "/old", ToPath: "/new", Enabled: true},
	})
	if err != nil {
		t.Fatalf("CreateRedirect: %v", err)
	}

	updated, err := service.UpdateRedirect(context.Background(), UpdateRedirectInput{
		ActorID:         actor,
		RedirectID:      redirect.ID,
		ExpectedVersion: redirect.Version,
		Draft:           domain.RedirectDraft{FromPath: "/old", ToPath: "/newer", Enabled: true},
	})
	if err != nil {
		t.Fatalf("UpdateRedirect: %v", err)
	}
	if updated.Version != 2 || updated.ToPath != "/newer" {
		t.Fatalf("updated = %+v", updated)
	}

	if _, err := service.UpdateRedirect(context.Background(), UpdateRedirectInput{
		ActorID:         actor,
		RedirectID:      redirect.ID,
		ExpectedVersion: redirect.Version,
		Draft:           domain.RedirectDraft{FromPath: "/old", ToPath: "/other"},
	}); !apperrors.IsCode(err, apperrors.CodePreconditionFailed) {
		t.Fatalf("conflict error = %v", err)
	}
}

func TestDeleteRedirect(t *testing.T) {
	store := newFakeRedirectStore()
	service, _, auditor := newTestService(t, store)
	actor := mustUUID(t)

	redirect, err := service.CreateRedirect(context.Background(), CreateRedirectInput{
		ActorID: actor,
		Draft:   domain.RedirectDraft{FromPath: "/old", ToPath: "/new", Enabled: true},
	})
	if err != nil {
		t.Fatalf("CreateRedirect: %v", err)
	}
	if err := service.DeleteRedirect(context.Background(), DeleteRedirectInput{
		ActorID:         actor,
		RedirectID:      redirect.ID,
		ExpectedVersion: redirect.Version,
	}); err != nil {
		t.Fatalf("DeleteRedirect: %v", err)
	}
	if _, err := service.GetRedirect(context.Background(), redirect.ID); !apperrors.IsCode(err, apperrors.CodeNotFound) {
		t.Fatalf("get error = %v", err)
	}
	if len(auditor.events) != 2 || auditor.events[1].Action != ports.ActionRedirectDeleted {
		t.Fatalf("audit = %+v", auditor.events)
	}
}

func TestListRedirects(t *testing.T) {
	store := newFakeRedirectStore()
	service, fakeClock, _ := newTestService(t, store)

	for index := 0; index < 3; index++ {
		seedRedirect(store, domain.Redirect{
			FromPath:  fmt.Sprintf("/old-%d", index),
			ToPath:    "/new",
			Enabled:   index != 2,
			CreatedAt: fakeClock.Now().Add(time.Duration(index) * time.Second),
		})
	}

	result, err := service.ListRedirects(context.Background(), ListRedirectsInput{Limit: 1})
	if err != nil {
		t.Fatalf("ListRedirects: %v", err)
	}
	if len(result.Redirects) != 1 || result.NextCursor == "" {
		t.Fatalf("result = %+v", result)
	}

	result, err = service.ListRedirects(context.Background(), ListRedirectsInput{Limit: 10, Cursor: result.NextCursor})
	if err != nil {
		t.Fatalf("ListRedirects: %v", err)
	}
	if len(result.Redirects) != 2 {
		t.Fatalf("second page = %+v", result)
	}

	enabled := true
	result, err = service.ListRedirects(context.Background(), ListRedirectsInput{Enabled: &enabled})
	if err != nil {
		t.Fatalf("ListRedirects: %v", err)
	}
	if len(result.Redirects) != 2 {
		t.Fatalf("enabled filter = %+v", result)
	}
}

func TestResolveRedirect(t *testing.T) {
	store := newFakeRedirectStore()
	service, _, _ := newTestService(t, store)

	seedRedirect(store, domain.Redirect{FromPath: "/old", ToPath: "/new", Enabled: true})
	seedRedirect(store, domain.Redirect{FromPath: "/legacy/", ToPath: "/modern/", MatchType: domain.MatchTypePrefix, Enabled: true})
	seedRedirect(store, domain.Redirect{FromPath: "/legacy/a", ToPath: "/exact", Enabled: true})
	seedRedirect(store, domain.Redirect{FromPath: "/off", ToPath: "/new", Enabled: false})

	tests := []struct {
		path     string
		found    bool
		location string
	}{
		{path: "/old", found: true, location: "/new"},
		{path: "/legacy/a/b", found: true, location: "/modern/a/b"},
		{path: "/legacy/a", found: true, location: "/exact"},
		{path: "/off", found: false},
		{path: "/missing", found: false},
	}
	for _, test := range tests {
		resolved, found, err := service.ResolveRedirect(context.Background(), test.path)
		if err != nil {
			t.Fatalf("ResolveRedirect(%q): %v", test.path, err)
		}
		if found != test.found {
			t.Fatalf("ResolveRedirect(%q) found = %v, want %v", test.path, found, test.found)
		}
		if found && resolved.Location != test.location {
			t.Fatalf("ResolveRedirect(%q) = %q, want %q", test.path, resolved.Location, test.location)
		}
	}

	if _, _, err := service.ResolveRedirect(context.Background(), "old"); !apperrors.IsCode(err, apperrors.CodeValidation) {
		t.Fatalf("validation error = %v", err)
	}
}

func TestSitemapMergeCacheAndStale(t *testing.T) {
	store := newFakeRedirectStore()
	source := &fakeSitemapSource{entries: []domain.SitemapEntry{
		{Path: "/about", LastModified: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)},
		{Path: "/about"},
		{Path: "/news/first"},
	}}
	service, fakeClock, _ := newTestService(t, store, source)
	service.staticSitemap = []domain.SitemapEntry{{Path: "/", ChangeFreq: domain.SitemapChangeDaily}}

	document, err := service.Sitemap(context.Background())
	if err != nil {
		t.Fatalf("Sitemap: %v", err)
	}
	if source.calls != 1 {
		t.Fatalf("source calls = %d", source.calls)
	}
	body := string(document.Parts[0].XML)
	if strings.Count(body, "<loc>https://example.com/about</loc>") != 1 {
		t.Fatalf("duplicate sitemap entry:\n%s", body)
	}
	if !strings.Contains(body, "<loc>https://example.com/news/first</loc>") {
		t.Fatalf("sitemap body:\n%s", body)
	}

	if _, err := service.Sitemap(context.Background()); err != nil {
		t.Fatalf("Sitemap cached: %v", err)
	}
	if source.calls != 1 {
		t.Fatalf("cached source calls = %d", source.calls)
	}

	fakeClock.Advance(2 * time.Minute)
	if _, err := service.Sitemap(context.Background()); err != nil {
		t.Fatalf("Sitemap refresh: %v", err)
	}
	if source.calls != 2 {
		t.Fatalf("refreshed source calls = %d", source.calls)
	}

	source.err = fmt.Errorf("source unavailable")
	fakeClock.Advance(2 * time.Minute)
	if _, err := service.Sitemap(context.Background()); err != nil {
		t.Fatalf("Sitemap stale: %v", err)
	}
	if source.calls != 3 {
		t.Fatalf("stale source calls = %d", source.calls)
	}

	fakeClock.Advance(2 * time.Hour)
	if _, err := service.Sitemap(context.Background()); !apperrors.IsCode(err, apperrors.CodeUnavailable) {
		t.Fatalf("expired error = %v", err)
	}
}

func TestSitemapMaxEntries(t *testing.T) {
	store := newFakeRedirectStore()
	service, _, _ := newTestService(t, store)
	service.staticSitemap = []domain.SitemapEntry{{Path: "/one"}, {Path: "/two"}}
	service.sitemapMaxEntries = 1

	if _, err := service.Sitemap(context.Background()); !apperrors.IsCode(err, apperrors.CodeUnavailable) {
		t.Fatalf("error = %v", err)
	}
}

func TestSitemapParts(t *testing.T) {
	entries := make([]domain.SitemapEntry, 0, domain.MaxSitemapPartSize+1)
	for index := 0; index <= domain.MaxSitemapPartSize; index++ {
		entries = append(entries, domain.SitemapEntry{Path: fmt.Sprintf("/p/%d", index)})
	}
	document := renderSitemapDocument("https://example.com", entries)
	if len(document.Parts) != 2 {
		t.Fatalf("parts = %d", len(document.Parts))
	}
	if len(document.Index) == 0 || !strings.Contains(string(document.Index), "sitemap-2.xml") {
		t.Fatalf("index = %s", document.Index)
	}
}

func TestRobots(t *testing.T) {
	store := newFakeRedirectStore()
	service, _, _ := newTestService(t, store)

	body, etag := service.Robots()
	if len(body) == 0 || etag == "" {
		t.Fatalf("robots body=%q etag=%q", body, etag)
	}
	_, again := service.Robots()
	if again != etag {
		t.Fatalf("robots etag changed")
	}
}

func newTestService(t *testing.T, store *fakeRedirectStore, sources ...ports.SitemapSource) (*Service, *clock.Fake, *fakeAuditor) {
	t.Helper()
	fakeClock := clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	auditor := &fakeAuditor{}
	robots, err := domain.NormalizeRobots(domain.RobotsConfig{UserAgent: "*"}, "https://example.com/sitemap.xml")
	if err != nil {
		t.Fatalf("NormalizeRobots: %v", err)
	}
	service, err := New(Config{
		Store:             store,
		Clock:             fakeClock,
		Logger:            logger.Nop(),
		Auditor:           auditor,
		SiteURL:           "https://example.com",
		Sources:           sources,
		SitemapCacheTTL:   time.Minute,
		SitemapStaleTTL:   time.Hour,
		SitemapMaxEntries: 1000,
		Robots:            robots,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return service, fakeClock, auditor
}
