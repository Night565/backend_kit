package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

type SitemapPart struct {
	Number int
	XML    []byte
	ETag   string
}

type SitemapDocument struct {
	Index     []byte
	IndexETag string
	Parts     []SitemapPart
}

func (d SitemapDocument) Part(number int) (SitemapPart, bool) {
	if number < 1 || number > len(d.Parts) {
		return SitemapPart{}, false
	}
	return d.Parts[number-1], true
}

func (s *Service) Sitemap(ctx context.Context) (SitemapDocument, error) {
	now := s.clock.Now().UTC()

	s.sitemapMu.Lock()
	defer s.sitemapMu.Unlock()

	if s.sitemapDoc != nil && now.Before(s.sitemapFreshUntil) {
		return *s.sitemapDoc, nil
	}

	entries, err := s.buildSitemap(ctx)
	if err != nil {
		if s.sitemapDoc != nil && now.Before(s.sitemapStaleUntil) {
			s.logger(ctx).Warn("seo sitemap refresh failed; serving stale cache", "error", err)
			return *s.sitemapDoc, nil
		}
		return SitemapDocument{}, apperrors.Unavailable("Sitemap is temporarily unavailable").WithCause(err)
	}

	document := renderSitemapDocument(s.siteURL, entries)
	s.sitemapDoc = &document
	s.sitemapFreshUntil = now.Add(s.sitemapCacheTTL)
	s.sitemapStaleUntil = s.sitemapFreshUntil.Add(s.sitemapStaleTTL)
	return document, nil
}

func (s *Service) Robots() ([]byte, string) {
	return s.robots, etagFor(s.robots)
}

func (s *Service) buildSitemap(ctx context.Context) ([]domain.SitemapEntry, error) {
	entries := make([]domain.SitemapEntry, 0, len(s.staticSitemap))
	seen := make(map[string]struct{}, len(s.staticSitemap))

	appendEntry := func(entry domain.SitemapEntry) error {
		normalized, err := domain.NormalizeSitemapEntry(entry)
		if err != nil {
			return err
		}
		if _, ok := seen[normalized.Path]; ok {
			return nil
		}
		if len(entries) >= s.sitemapMaxEntries {
			return fmt.Errorf("sitemap contains more than %d entries", s.sitemapMaxEntries)
		}
		seen[normalized.Path] = struct{}{}
		entries = append(entries, normalized)
		return nil
	}

	for _, entry := range s.staticSitemap {
		if err := appendEntry(entry); err != nil {
			return nil, err
		}
	}

	for index, source := range s.sources {
		list, err := source.SitemapEntries(ctx)
		if err != nil {
			return nil, fmt.Errorf("sitemap source %d: %w", index, err)
		}
		for _, entry := range list {
			if err := appendEntry(entry); err != nil {
				return nil, fmt.Errorf("sitemap source %d: %w", index, err)
			}
		}
	}

	sort.Slice(entries, func(left, right int) bool {
		return entries[left].Path < entries[right].Path
	})
	return entries, nil
}

func renderSitemapDocument(siteURL string, entries []domain.SitemapEntry) SitemapDocument {
	partCount := (len(entries) + domain.MaxSitemapPartSize - 1) / domain.MaxSitemapPartSize
	if partCount == 0 {
		partCount = 1
	}

	parts := make([]SitemapPart, 0, partCount)
	for index := 0; index < partCount; index++ {
		start := index * domain.MaxSitemapPartSize
		end := start + domain.MaxSitemapPartSize
		if end > len(entries) {
			end = len(entries)
		}
		xml := domain.RenderSitemap(siteURL, entries[start:end])
		parts = append(parts, SitemapPart{
			Number: index + 1,
			XML:    xml,
			ETag:   etagFor(xml),
		})
	}

	document := SitemapDocument{Parts: parts}
	if partCount > 1 {
		document.Index = domain.RenderSitemapIndex(siteURL, partCount)
		document.IndexETag = etagFor(document.Index)
	}
	return document
}

func etagFor(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}
