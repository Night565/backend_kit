package application

import (
	"bytes"
	"context"
	stderrors "errors"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

type fakeStore struct {
	entries   map[uuid.UUID]domain.Entry
	revisions map[uuid.UUID][]domain.Revision
	inTxCalls int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		entries:   make(map[uuid.UUID]domain.Entry),
		revisions: make(map[uuid.UUID][]domain.Revision),
	}
}

func (s *fakeStore) Entries() ports.EntryRepository {
	return &fakeEntries{store: s}
}

func (s *fakeStore) Revisions() ports.RevisionRepository {
	return &fakeRevisions{store: s}
}

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, ports.Store) error) error {
	s.inTxCalls++
	return fn(ctx, s)
}

type fakeEntries struct {
	store *fakeStore
}

func (r *fakeEntries) Insert(_ context.Context, entry domain.Entry) error {
	for _, current := range r.store.entries {
		if current.Type == entry.Type && current.Slug == entry.Slug {
			return ports.ErrSlugTaken
		}
	}
	r.store.entries[entry.ID] = entry
	return nil
}

func (r *fakeEntries) Get(_ context.Context, id uuid.UUID) (domain.Entry, error) {
	entry, ok := r.store.entries[id]
	if !ok {
		return domain.Entry{}, ports.ErrNotFound
	}
	return r.store.hydrate(entry), nil
}

func (r *fakeEntries) GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Entry, error) {
	return r.Get(ctx, id)
}

func (r *fakeEntries) List(_ context.Context, filter ports.EntryListFilter) ([]domain.Entry, error) {
	result := make([]domain.Entry, 0)
	for _, entry := range r.store.entries {
		if entry.Type != filter.Type {
			continue
		}
		if filter.Status == "" {
			if entry.Status == domain.StatusArchived {
				continue
			}
		} else if entry.EffectiveStatus(filter.Now) != filter.Status {
			continue
		}
		if filter.Featured != nil && entry.Featured != *filter.Featured {
			continue
		}
		hydrated := r.store.hydrate(entry)
		hydrated.HasUnpublishedChanges = hydrated.DraftChanged()
		result = append(result, hydrated)
		if len(result) == filter.Limit {
			break
		}
	}
	return result, nil
}

func (r *fakeEntries) UpdateDraft(_ context.Context, id uuid.UUID, expectedVersion int64, draft domain.Draft, at time.Time) (domain.Entry, error) {
	entry, ok := r.store.entries[id]
	if !ok {
		return domain.Entry{}, ports.ErrNotFound
	}
	if entry.Version != expectedVersion {
		return domain.Entry{}, ports.ErrConflict
	}
	if entry.Status == domain.StatusArchived {
		return domain.Entry{}, ports.ErrConflict
	}
	for _, current := range r.store.entries {
		if current.ID != id && current.Type == entry.Type && current.Slug == draft.Slug {
			return domain.Entry{}, ports.ErrSlugTaken
		}
	}
	entry.ApplyDraft(draft)
	entry.Version++
	entry.UpdatedAt = at
	r.store.entries[id] = entry
	return r.store.hydrate(entry), nil
}

func (r *fakeEntries) MarkPublished(_ context.Context, id uuid.UUID, expectedVersion int64, revisionID uuid.UUID, slug string, publishedAt, at time.Time) (domain.Entry, error) {
	entry, ok := r.store.entries[id]
	if !ok {
		return domain.Entry{}, ports.ErrNotFound
	}
	if entry.Version != expectedVersion {
		return domain.Entry{}, ports.ErrConflict
	}
	entry.Status = domain.StatusPublished
	entry.PublishedRevisionID = &revisionID
	entry.PublishedSlug = slug
	entry.PublishedAt = &publishedAt
	entry.Version++
	entry.UpdatedAt = at
	r.store.entries[id] = entry
	return r.store.hydrate(entry), nil
}

func (r *fakeEntries) ClearPublication(_ context.Context, id uuid.UUID, expectedVersion int64, status domain.Status, at time.Time) (domain.Entry, error) {
	entry, ok := r.store.entries[id]
	if !ok {
		return domain.Entry{}, ports.ErrNotFound
	}
	if entry.Version != expectedVersion {
		return domain.Entry{}, ports.ErrConflict
	}
	entry.Status = status
	entry.PublishedRevisionID = nil
	entry.PublishedSlug = ""
	entry.PublishedAt = nil
	entry.ArchivedAt = nil
	if status == domain.StatusArchived {
		entry.ArchivedAt = &at
	}
	entry.Version++
	entry.UpdatedAt = at
	r.store.entries[id] = entry
	return r.store.hydrate(entry), nil
}

func (r *fakeEntries) Unarchive(_ context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Entry, error) {
	entry, ok := r.store.entries[id]
	if !ok {
		return domain.Entry{}, ports.ErrNotFound
	}
	if entry.Version != expectedVersion {
		return domain.Entry{}, ports.ErrConflict
	}
	entry.Status = domain.StatusDraft
	entry.ArchivedAt = nil
	entry.Version++
	entry.UpdatedAt = at
	r.store.entries[id] = entry
	return r.store.hydrate(entry), nil
}

func (r *fakeEntries) GetPublished(_ context.Context, entryType domain.EntryType, slug string, now time.Time) (domain.PublishedEntry, error) {
	for _, entry := range r.store.entries {
		if entry.Type != entryType || !entry.Visible(now) || entry.PublishedSlug != slug {
			continue
		}
		revision, ok := r.store.findRevision(entry.ID, *entry.PublishedRevisionID)
		if !ok || entry.PublishedAt == nil {
			return domain.PublishedEntry{}, ports.ErrNotFound
		}
		return domain.PublishedEntry{
			EntryID:     entry.ID,
			Type:        entry.Type,
			Revision:    revision,
			PublishedAt: *entry.PublishedAt,
		}, nil
	}
	return domain.PublishedEntry{}, ports.ErrNotFound
}

func (r *fakeEntries) ListPublishedRefs(_ context.Context, filter ports.PublishedRefFilter) ([]ports.PublishedRef, error) {
	refs := make([]ports.PublishedRef, 0)
	for _, entry := range r.store.entries {
		if entry.Status != domain.StatusPublished || entry.PublishedAt == nil || entry.PublishedAt.After(filter.Now) {
			continue
		}
		if !filter.Cursor.PublishedAt.IsZero() {
			if entry.PublishedAt.Before(filter.Cursor.PublishedAt) ||
				(entry.PublishedAt.Equal(filter.Cursor.PublishedAt) && bytes.Compare(entry.ID[:], filter.Cursor.ID[:]) <= 0) {
				continue
			}
		}
		noIndex := false
		if entry.Published != nil {
			noIndex = entry.Published.SEO.NoIndex
		}
		refs = append(refs, ports.PublishedRef{
			EntryID:     entry.ID,
			Type:        entry.Type,
			Slug:        entry.PublishedSlug,
			PublishedAt: *entry.PublishedAt,
			NoIndex:     noIndex,
		})
	}
	sort.Slice(refs, func(left, right int) bool {
		if refs[left].PublishedAt.Equal(refs[right].PublishedAt) {
			return bytes.Compare(refs[left].EntryID[:], refs[right].EntryID[:]) < 0
		}
		return refs[left].PublishedAt.Before(refs[right].PublishedAt)
	})
	if len(refs) > filter.Limit {
		refs = refs[:filter.Limit]
	}
	return refs, nil
}

func (r *fakeEntries) ListPublished(_ context.Context, filter ports.PublishedListFilter) ([]domain.PublishedEntry, error) {
	result := make([]domain.PublishedEntry, 0)
	for _, entry := range r.store.entries {
		if entry.Type != filter.Type || !entry.Visible(filter.Now) {
			continue
		}
		revision, ok := r.store.findRevision(entry.ID, *entry.PublishedRevisionID)
		if !ok || entry.PublishedAt == nil {
			continue
		}
		if filter.Tag != "" {
			found := false
			for _, tag := range revision.Tags {
				if tag == filter.Tag {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if filter.Featured != nil && revision.Featured != *filter.Featured {
			continue
		}
		result = append(result, domain.PublishedEntry{
			EntryID:     entry.ID,
			Type:        entry.Type,
			Revision:    revision,
			PublishedAt: *entry.PublishedAt,
		})
		if len(result) == filter.Limit {
			break
		}
	}
	return result, nil
}

func (r *fakeEntries) PurgeArchived(_ context.Context, olderThan time.Time, limit int) (int, error) {
	deleted := 0
	for id, entry := range r.store.entries {
		if deleted == limit {
			break
		}
		if entry.Status == domain.StatusArchived && entry.ArchivedAt != nil && entry.ArchivedAt.Before(olderThan) {
			delete(r.store.entries, id)
			delete(r.store.revisions, id)
			deleted++
		}
	}
	return deleted, nil
}

type fakeRevisions struct {
	store *fakeStore
}

func (r *fakeRevisions) Insert(_ context.Context, revision domain.Revision) (domain.Revision, error) {
	if _, ok := r.store.entries[revision.EntryID]; !ok {
		return domain.Revision{}, stderrors.New("entry is missing")
	}
	number := 0
	for _, current := range r.store.revisions[revision.EntryID] {
		if current.Number > number {
			number = current.Number
		}
	}
	revision.Number = number + 1
	r.store.revisions[revision.EntryID] = append(r.store.revisions[revision.EntryID], revision)
	return revision, nil
}

func (r *fakeRevisions) Get(_ context.Context, entryID, revisionID uuid.UUID) (domain.Revision, error) {
	revision, ok := r.store.findRevision(entryID, revisionID)
	if !ok {
		return domain.Revision{}, ports.ErrNotFound
	}
	return revision, nil
}

func (r *fakeRevisions) List(_ context.Context, filter ports.RevisionListFilter) ([]domain.Revision, error) {
	result := make([]domain.Revision, 0)
	for _, revision := range r.store.revisions[filter.EntryID] {
		if filter.Cursor.Number > 0 && revision.Number >= filter.Cursor.Number {
			continue
		}
		result = append(result, revision)
		if len(result) == filter.Limit {
			break
		}
	}
	return result, nil
}

func (r *fakeRevisions) Trim(context.Context, int, int) (int, error) {
	return 0, nil
}

func (s *fakeStore) hydrate(entry domain.Entry) domain.Entry {
	if entry.PublishedRevisionID == nil {
		return entry
	}
	revision, ok := s.findRevision(entry.ID, *entry.PublishedRevisionID)
	if ok {
		entry.Published = &revision
	}
	return entry
}

func (s *fakeStore) findRevision(entryID, revisionID uuid.UUID) (domain.Revision, bool) {
	for _, revision := range s.revisions[entryID] {
		if revision.ID == revisionID {
			return revision, true
		}
	}
	return domain.Revision{}, false
}

type fakePublisher struct {
	events []events.Event
}

func (p *fakePublisher) Publish(_ context.Context, event events.Event) error {
	p.events = append(p.events, event)
	return nil
}

type fakeAuditor struct {
	events []ports.AuditEvent
}

func (a *fakeAuditor) Record(_ context.Context, event ports.AuditEvent) {
	a.events = append(a.events, event)
}
