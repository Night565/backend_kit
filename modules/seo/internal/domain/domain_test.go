package domain

import (
	"strings"
	"testing"
	"time"
)

func TestNormalizePath(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "simple", input: "/old-page", want: "/old-page"},
		{name: "root", input: "/", want: "/"},
		{name: "encoded space", input: "/a%20b", want: "/a b"},
		{name: "trim", input: "  /about  ", want: "/about"},
		{name: "missing slash", input: "about", wantErr: true},
		{name: "scheme relative", input: "//example.com/a", wantErr: true},
		{name: "absolute", input: "https://example.com/a", wantErr: true},
		{name: "query", input: "/a?x=1", wantErr: true},
		{name: "fragment", input: "/a#top", wantErr: true},
		{name: "double slash", input: "/a//b", wantErr: true},
		{name: "dot segment", input: "/a/../b", wantErr: true},
		{name: "encoded slash", input: "/a%2fb", wantErr: true},
		{name: "backslash", input: `/a\b`, wantErr: true},
		{name: "control", input: "/a\nb", wantErr: true},
		{name: "empty", input: "", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := NormalizePath(test.input, "path")
			if test.wantErr {
				if err == nil {
					t.Fatalf("NormalizePath(%q) = %q, want error", test.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizePath(%q) error = %v", test.input, err)
			}
			if got != test.want {
				t.Fatalf("NormalizePath(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestNormalizeRedirect(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		draft, err := NormalizeRedirect(RedirectDraft{FromPath: "/old", ToPath: "/new"})
		if err != nil {
			t.Fatalf("NormalizeRedirect: %v", err)
		}
		if draft.MatchType != MatchTypeExact || draft.StatusCode != 301 {
			t.Fatalf("draft = %+v", draft)
		}
	})

	t.Run("prefix", func(t *testing.T) {
		draft, err := NormalizeRedirect(RedirectDraft{
			FromPath:   "/old/",
			ToPath:     "/new/",
			MatchType:  MatchTypePrefix,
			StatusCode: 308,
			Enabled:    true,
		})
		if err != nil {
			t.Fatalf("NormalizeRedirect: %v", err)
		}
		if draft.FromPath != "/old/" || draft.StatusCode != 308 || !draft.Enabled {
			t.Fatalf("draft = %+v", draft)
		}
	})

	t.Run("prefix needs trailing slash", func(t *testing.T) {
		_, err := NormalizeRedirect(RedirectDraft{FromPath: "/old", ToPath: "/new", MatchType: MatchTypePrefix})
		if err == nil {
			t.Fatal("expected an error")
		}
	})

	t.Run("self loop", func(t *testing.T) {
		_, err := NormalizeRedirect(RedirectDraft{FromPath: "/old", ToPath: "/old"})
		if err == nil {
			t.Fatal("expected an error")
		}
	})

	t.Run("prefix self loop", func(t *testing.T) {
		_, err := NormalizeRedirect(RedirectDraft{FromPath: "/old/", ToPath: "/old/", MatchType: MatchTypePrefix})
		if err == nil {
			t.Fatal("expected an error")
		}
	})

	t.Run("prefix target with query", func(t *testing.T) {
		_, err := NormalizeRedirect(RedirectDraft{FromPath: "/old/", ToPath: "/new/?x=1", MatchType: MatchTypePrefix})
		if err == nil {
			t.Fatal("expected an error")
		}
	})

	t.Run("absolute target", func(t *testing.T) {
		draft, err := NormalizeRedirect(RedirectDraft{FromPath: "/old", ToPath: "https://example.com/new?x=1"})
		if err != nil {
			t.Fatalf("NormalizeRedirect: %v", err)
		}
		if draft.ToPath != "https://example.com/new?x=1" {
			t.Fatalf("ToPath = %q", draft.ToPath)
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		_, err := NormalizeRedirect(RedirectDraft{FromPath: "/old", ToPath: "/new", StatusCode: 303})
		if err == nil {
			t.Fatal("expected an error")
		}
	})
}

func TestMatchCandidates(t *testing.T) {
	candidates := MatchCandidates("/a/b/c")
	want := []string{"/a/b/c", "/a/", "/a/b/", "/"}
	if len(candidates) != len(want) {
		t.Fatalf("candidates = %v, want %v", candidates, want)
	}
	for _, value := range want {
		found := false
		for _, candidate := range candidates {
			if candidate == value {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("candidates %v missing %q", candidates, value)
		}
	}

	if got := MatchCandidates("/"); len(got) != 1 || got[0] != "/" {
		t.Fatalf("root candidates = %v", got)
	}
}

func TestRedirectLocation(t *testing.T) {
	exact := Redirect{FromPath: "/old", ToPath: "/new?x=1", MatchType: MatchTypeExact}
	if got := exact.Location("/old"); got != "/new?x=1" {
		t.Fatalf("exact location = %q", got)
	}

	prefix := Redirect{FromPath: "/old/", ToPath: "/new/", MatchType: MatchTypePrefix}
	if got := prefix.Location("/old/one/two"); got != "/new/one/two" {
		t.Fatalf("prefix location = %q", got)
	}
	if got := prefix.Location("/old/"); got != "/new/" {
		t.Fatalf("prefix root location = %q", got)
	}

	absolute := Redirect{FromPath: "/old/", ToPath: "https://example.com/new", MatchType: MatchTypePrefix}
	if got := absolute.Location("/old/a"); got != "https://example.com/new/a" {
		t.Fatalf("absolute location = %q", got)
	}
}

func TestNormalizeSiteURL(t *testing.T) {
	tests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{input: "https://example.com", want: "https://example.com"},
		{input: "https://example.com/", want: "https://example.com"},
		{input: "http://localhost:3000", want: "http://localhost:3000"},
		{input: "https://example.com/path", wantErr: true},
		{input: "https://example.com?x=1", wantErr: true},
		{input: "ftp://example.com", wantErr: true},
		{input: "", wantErr: true},
	}
	for _, test := range tests {
		got, err := NormalizeSiteURL(test.input)
		if test.wantErr {
			if err == nil {
				t.Fatalf("NormalizeSiteURL(%q) = %q, want error", test.input, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("NormalizeSiteURL(%q) error = %v", test.input, err)
		}
		if got != test.want {
			t.Fatalf("NormalizeSiteURL(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestSitemapRendering(t *testing.T) {
	entries := []SitemapEntry{
		{
			Path:         "/about",
			LastModified: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
			ChangeFreq:   SitemapChangeWeekly,
			Priority:     0.8,
		},
		{Path: "/a&b", Priority: 1},
	}
	xml := string(RenderSitemap("https://example.com", entries))
	for _, want := range []string{
		`<loc>https://example.com/about</loc>`,
		`<loc>https://example.com/a&amp;b</loc>`,
		`<lastmod>2026-12-11T12:00:00Z</lastmod>`,
		`<changefreq>weekly</changefreq>`,
		`<priority>0.8</priority>`,
	} {
		if !strings.Contains(xml, want) {
			t.Fatalf("sitemap missing %q:\n%s", want, xml)
		}
	}

	index := string(RenderSitemapIndex("https://example.com", 2))
	if !strings.Contains(index, `<loc>https://example.com/sitemap-2.xml</loc>`) {
		t.Fatalf("unexpected index:\n%s", index)
	}
}

func TestNormalizeRobots(t *testing.T) {
	robots, err := NormalizeRobots(RobotsConfig{
		UserAgent:  "Googlebot",
		Allow:      []string{"/public/"},
		Disallow:   []string{"/admin/"},
		CrawlDelay: 10,
		Host:       "example.com",
	}, "https://example.com/sitemap.xml")
	if err != nil {
		t.Fatalf("NormalizeRobots: %v", err)
	}
	body := string(robots.Body())
	for _, want := range []string{
		"User-agent: Googlebot",
		"Allow: /public/",
		"Disallow: /admin/",
		"Crawl-delay: 10",
		"Host: example.com",
		"Sitemap: https://example.com/sitemap.xml",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("robots missing %q:\n%s", want, body)
		}
	}

	disallowAll, err := NormalizeRobots(RobotsConfig{DisallowAll: true}, "https://example.com/sitemap.xml")
	if err != nil {
		t.Fatalf("NormalizeRobots: %v", err)
	}
	if got := string(disallowAll.Body()); !strings.Contains(got, "Disallow: /") || strings.Contains(got, "Sitemap:") {
		t.Fatalf("unexpected disallow-all robots:\n%s", got)
	}

	if _, err := NormalizeRobots(RobotsConfig{UserAgent: "bad\nagent"}, ""); err == nil {
		t.Fatal("expected an error for a CRLF user agent")
	}
	if _, err := NormalizeRobots(RobotsConfig{Disallow: []string{"admin"}}, ""); err == nil {
		t.Fatal("expected an error for a relative robots path")
	}
	wildcards, err := NormalizeRobots(RobotsConfig{Disallow: []string{"/*?*"}}, "")
	if err != nil || !strings.Contains(string(wildcards.Body()), "Disallow: /*?*") {
		t.Fatalf("wildcard robots = %v, %v", wildcards.Body(), err)
	}
}

func FuzzNormalizePath(f *testing.F) {
	for _, seed := range []string{"/", "/a", "/a/b", "/a%20b", "//evil", "https://example.com", "/a?x=1"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		path, err := NormalizePath(input, "path")
		if err != nil {
			return
		}
		if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
			t.Fatalf("normalized path = %q", path)
		}
	})
}
