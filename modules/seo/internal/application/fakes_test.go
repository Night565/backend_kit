package application

import (
	"bytes"
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/seo/internal/application/ports"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

type fakeRedirectStore struct {
	redirects map[uuid.UUID]domain.Redirect
}

func newFakeRedirectStore() *fakeRedirectStore {
	return &fakeRedirectStore{redirects: make(map[uuid.UUID]domain.Redirect)}
}

func (s *fakeRedirectStore) Redirects() ports.RedirectRepository {
	return &fakeRedirectRepository{store: s}
}

type fakeRedirectRepository struct {
	store *fakeRedirectStore
}

func (r *fakeRedirectRepository) Insert(_ context.Context, redirect domain.Redirect) error {
	for _, current := range r.store.redirects {
		if current.MatchType == redirect.MatchType && current.FromPath == redirect.FromPath {
			return ports.ErrRedirectTaken
		}
	}
	r.store.redirects[redirect.ID] = redirect
	return nil
}

func (r *fakeRedirectRepository) Get(_ context.Context, id uuid.UUID) (domain.Redirect, error) {
	redirect, ok := r.store.redirects[id]
	if !ok {
		return domain.Redirect{}, ports.ErrNotFound
	}
	return redirect, nil
}

func (r *fakeRedirectRepository) List(_ context.Context, filter ports.RedirectListFilter) ([]domain.Redirect, error) {
	result := make([]domain.Redirect, 0, len(r.store.redirects))
	for _, redirect := range r.store.redirects {
		if filter.Enabled != nil && redirect.Enabled != *filter.Enabled {
			continue
		}
		if filter.MatchType != nil && redirect.MatchType != *filter.MatchType {
			continue
		}
		if filter.Query != "" && !bytes.HasPrefix([]byte(redirect.FromPath), []byte(filter.Query)) {
			continue
		}
		if !filter.Cursor.CreatedAt.IsZero() {
			if redirect.CreatedAt.After(filter.Cursor.CreatedAt) ||
				(redirect.CreatedAt.Equal(filter.Cursor.CreatedAt) && bytes.Compare(redirect.ID[:], filter.Cursor.ID[:]) >= 0) {
				continue
			}
		}
		result = append(result, redirect)
	}
	sort.Slice(result, func(left, right int) bool {
		if result[left].CreatedAt.Equal(result[right].CreatedAt) {
			return bytes.Compare(result[left].ID[:], result[right].ID[:]) > 0
		}
		return result[left].CreatedAt.After(result[right].CreatedAt)
	})
	if len(result) > filter.Limit {
		result = result[:filter.Limit]
	}
	return result, nil
}

func (r *fakeRedirectRepository) Update(_ context.Context, redirect domain.Redirect, expectedVersion int64) (domain.Redirect, error) {
	current, ok := r.store.redirects[redirect.ID]
	if !ok {
		return domain.Redirect{}, ports.ErrNotFound
	}
	if current.Version != expectedVersion {
		return domain.Redirect{}, ports.ErrConflict
	}
	current.FromPath = redirect.FromPath
	current.ToPath = redirect.ToPath
	current.MatchType = redirect.MatchType
	current.StatusCode = redirect.StatusCode
	current.Enabled = redirect.Enabled
	current.UpdatedBy = redirect.UpdatedBy
	current.UpdatedAt = redirect.UpdatedAt
	current.Version++
	r.store.redirects[current.ID] = current
	return current, nil
}

func (r *fakeRedirectRepository) Delete(_ context.Context, id uuid.UUID, expectedVersion int64) error {
	current, ok := r.store.redirects[id]
	if !ok {
		return ports.ErrNotFound
	}
	if current.Version != expectedVersion {
		return ports.ErrConflict
	}
	delete(r.store.redirects, id)
	return nil
}

func (r *fakeRedirectRepository) Resolve(_ context.Context, candidates []string) (domain.Redirect, error) {
	if len(candidates) == 0 {
		return domain.Redirect{}, ports.ErrNotFound
	}
	requestPath := candidates[0]
	candidateSet := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		candidateSet[candidate] = struct{}{}
	}

	var best *domain.Redirect
	for _, redirect := range r.store.redirects {
		if !redirect.Enabled {
			continue
		}
		if _, ok := candidateSet[redirect.FromPath]; !ok {
			continue
		}
		if redirect.MatchType == domain.MatchTypeExact && redirect.FromPath != requestPath {
			continue
		}
		if best == nil || betterRedirect(redirect, *best) {
			current := redirect
			best = &current
		}
	}
	if best == nil {
		return domain.Redirect{}, ports.ErrNotFound
	}
	return *best, nil
}

func betterRedirect(left, right domain.Redirect) bool {
	if len(left.FromPath) != len(right.FromPath) {
		return len(left.FromPath) > len(right.FromPath)
	}
	return left.MatchType == domain.MatchTypeExact && right.MatchType != domain.MatchTypeExact
}

type fakeSitemapSource struct {
	entries []domain.SitemapEntry
	err     error
	calls   int
}

func (s *fakeSitemapSource) SitemapEntries(context.Context) ([]domain.SitemapEntry, error) {
	s.calls++
	return s.entries, s.err
}

type fakeAuditor struct {
	events []ports.AuditEvent
}

func (a *fakeAuditor) Record(_ context.Context, event ports.AuditEvent) {
	a.events = append(a.events, event)
}

func seedRedirect(store *fakeRedirectStore, redirect domain.Redirect) {
	if redirect.ID == uuid.Nil {
		redirect.ID = uuid.New()
	}
	if redirect.MatchType == "" {
		redirect.MatchType = domain.MatchTypeExact
	}
	if redirect.StatusCode == 0 {
		redirect.StatusCode = 301
	}
	if redirect.Version == 0 {
		redirect.Version = 1
	}
	if redirect.CreatedAt.IsZero() {
		redirect.CreatedAt = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	}
	if redirect.UpdatedAt.IsZero() {
		redirect.UpdatedAt = redirect.CreatedAt
	}
	store.redirects[redirect.ID] = redirect
}
