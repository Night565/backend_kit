package application

import (
	"context"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
)

type SitemapRefsInput struct {
	Limit  int
	Cursor string
}

type SitemapRefsResult struct {
	Refs       []ports.SitemapRef
	NextCursor string
}

func (s *Service) SitemapRefs(ctx context.Context, in SitemapRefsInput) (SitemapRefsResult, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultSitemapLimit
	}
	if limit > MaxSitemapLimit {
		limit = MaxSitemapLimit
	}

	var cursor ports.SitemapCursor
	if strings.TrimSpace(in.Cursor) != "" {
		decoded, err := decodeSitemapCursor(in.Cursor)
		if err != nil {
			return SitemapRefsResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		cursor = decoded
	}

	refs, err := s.store.SitemapRefs(ctx, ports.SitemapRefFilter{
		Now:    s.clock.Now().UTC(),
		Limit:  limit + 1,
		Cursor: cursor,
	})
	if err != nil {
		return SitemapRefsResult{}, mapProductStoreError(err)
	}

	result := SitemapRefsResult{Refs: refs}
	if len(refs) > limit {
		result.Refs = refs[:limit]
		next, err := nextSitemapCursor(result.Refs)
		if err != nil {
			return SitemapRefsResult{}, apperrors.Internal(err)
		}
		result.NextCursor = next
	}
	return result, nil
}
