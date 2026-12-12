package domain

import (
	"encoding/xml"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	SitemapChangeAlways  = "always"
	SitemapChangeHourly  = "hourly"
	SitemapChangeDaily   = "daily"
	SitemapChangeWeekly  = "weekly"
	SitemapChangeMonthly = "monthly"
	SitemapChangeYearly  = "yearly"
	SitemapChangeNever   = "never"
)

type SitemapEntry struct {
	Path         string
	LastModified time.Time
	ChangeFreq   string
	Priority     float64
}

func NormalizeSitemapEntry(entry SitemapEntry) (SitemapEntry, error) {
	path, err := NormalizePath(entry.Path, "path")
	if err != nil {
		return SitemapEntry{}, err
	}
	entry.Path = path

	changeFreq := strings.ToLower(strings.TrimSpace(entry.ChangeFreq))
	if changeFreq != "" && !validChangeFreq(changeFreq) {
		return SitemapEntry{}, &FieldError{Field: "changefreq", Code: "oneof"}
	}
	entry.ChangeFreq = changeFreq

	if entry.Priority < 0 || entry.Priority > 1 {
		return SitemapEntry{}, &FieldError{Field: "priority", Code: "range"}
	}
	if !entry.LastModified.IsZero() {
		entry.LastModified = entry.LastModified.UTC()
	}
	return entry, nil
}

func NormalizeSiteURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", &FieldError{Field: "site_url", Code: "required"}
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", &FieldError{Field: "site_url", Code: "invalid"}
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", &FieldError{Field: "site_url", Code: "invalid"}
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

func RenderSitemap(siteURL string, entries []SitemapEntry) []byte {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	builder.WriteString("\n")
	builder.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	builder.WriteString("\n")
	for _, entry := range entries {
		builder.WriteString("  <url>\n")
		builder.WriteString("    <loc>")
		writeEscaped(&builder, absoluteSitemapURL(siteURL, entry.Path))
		builder.WriteString("</loc>\n")
		if !entry.LastModified.IsZero() {
			builder.WriteString("    <lastmod>")
			builder.WriteString(entry.LastModified.UTC().Format(time.RFC3339))
			builder.WriteString("</lastmod>\n")
		}
		if entry.ChangeFreq != "" {
			builder.WriteString("    <changefreq>")
			builder.WriteString(entry.ChangeFreq)
			builder.WriteString("</changefreq>\n")
		}
		if entry.Priority > 0 {
			builder.WriteString("    <priority>")
			builder.WriteString(strconv.FormatFloat(entry.Priority, 'f', -1, 64))
			builder.WriteString("</priority>\n")
		}
		builder.WriteString("  </url>\n")
	}
	builder.WriteString("</urlset>\n")
	return []byte(builder.String())
}

func RenderSitemapIndex(siteURL string, parts int) []byte {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	builder.WriteString("\n")
	builder.WriteString(`<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	builder.WriteString("\n")
	for part := 1; part <= parts; part++ {
		builder.WriteString("  <sitemap>\n")
		builder.WriteString("    <loc>")
		writeEscaped(&builder, siteURL+"/sitemap-"+strconv.Itoa(part)+".xml")
		builder.WriteString("</loc>\n")
		builder.WriteString("  </sitemap>\n")
	}
	builder.WriteString("</sitemapindex>\n")
	return []byte(builder.String())
}

func absoluteSitemapURL(siteURL, path string) string {
	if path == "/" {
		return siteURL + "/"
	}
	return siteURL + path
}

func writeEscaped(builder *strings.Builder, value string) {
	_ = xml.EscapeText(builder, []byte(value))
}

func validChangeFreq(value string) bool {
	switch value {
	case SitemapChangeAlways, SitemapChangeHourly, SitemapChangeDaily,
		SitemapChangeWeekly, SitemapChangeMonthly, SitemapChangeYearly,
		SitemapChangeNever:
		return true
	default:
		return false
	}
}
