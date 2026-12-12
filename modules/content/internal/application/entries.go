package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

type CreateEntryInput struct {
	ActorID uuid.UUID
	Type    domain.EntryType
	Draft   domain.Draft
}

func (s *Service) CreateEntry(ctx context.Context, in CreateEntryInput) (domain.Entry, error) {
	if in.ActorID == uuid.Nil {
		return domain.Entry{}, apperrors.Unauthorized("Authentication required")
	}

	draft, err := domain.NormalizeDraft(in.Type, in.Draft, s.maxContentBytes)
	if err != nil {
		return domain.Entry{}, validationError(err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return domain.Entry{}, apperrors.Internal(err)
	}
	now := s.clock.Now().UTC()
	entry := domain.Entry{
		ID:        id,
		Type:      in.Type,
		Status:    domain.StatusDraft,
		Version:   1,
		CreatedBy: &in.ActorID,
		CreatedAt: now,
		UpdatedAt: now,
	}
	entry.ApplyDraft(draft)

	if err := s.store.Entries().Insert(ctx, entry); err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionEntryCreated,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		EntryID: entry.ID,
		Version: entry.Version,
	})

	return entry, nil
}

type UpdateEntryInput struct {
	ActorID         uuid.UUID
	EntryID         uuid.UUID
	Type            domain.EntryType
	ExpectedVersion int64
	Draft           domain.Draft
}

func (s *Service) UpdateEntry(ctx context.Context, in UpdateEntryInput) (domain.Entry, error) {
	if in.ActorID == uuid.Nil {
		return domain.Entry{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Entry{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	current, err := s.store.Entries().Get(ctx, in.EntryID)
	if err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}
	if current.Type != in.Type {
		return domain.Entry{}, apperrors.NotFound("Content entry not found")
	}
	if current.Status == domain.StatusArchived {
		return domain.Entry{}, apperrors.Conflict("Archived content entry cannot be edited")
	}

	draft, err := domain.NormalizeDraft(in.Type, in.Draft, s.maxContentBytes)
	if err != nil {
		return domain.Entry{}, validationError(err)
	}

	updated, err := s.store.Entries().UpdateDraft(ctx, in.EntryID, in.ExpectedVersion, draft, s.clock.Now().UTC())
	if err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}
	updated.HasUnpublishedChanges = updated.DraftChanged()

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionEntryUpdated,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		EntryID: updated.ID,
		Version: updated.Version,
	})

	return updated, nil
}

func (s *Service) GetEntry(ctx context.Context, entryType domain.EntryType, id uuid.UUID) (domain.Entry, error) {
	entry, err := s.store.Entries().Get(ctx, id)
	if err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}
	if entry.Type != entryType {
		return domain.Entry{}, apperrors.NotFound("Content entry not found")
	}
	entry.HasUnpublishedChanges = entry.DraftChanged()
	return entry, nil
}

type ListEntriesInput struct {
	Type     domain.EntryType
	Status   string
	Tag      string
	Featured *bool
	Limit    int
	Cursor   string
}

type ListEntriesResult struct {
	Entries    []domain.Entry
	NextCursor string
}

func (s *Service) ListEntries(ctx context.Context, in ListEntriesInput) (ListEntriesResult, error) {
	limit := normalizedLimit(in.Limit)

	filter := ports.EntryListFilter{
		Type:  in.Type,
		Limit: limit + 1,
		Now:   s.clock.Now().UTC(),
	}
	if in.Type == domain.EntryTypeArticle {
		filter.Featured = in.Featured
	}
	if strings.TrimSpace(in.Status) != "" {
		status, err := domain.ParseEffectiveStatus(in.Status)
		if err != nil {
			return ListEntriesResult{}, validationError(err)
		}
		filter.Status = status
	}
	if in.Type == domain.EntryTypeArticle && strings.TrimSpace(in.Tag) != "" {
		tag, err := domain.NormalizeTag(in.Tag)
		if err != nil {
			return ListEntriesResult{}, validationError(err)
		}
		filter.Tag = tag
	}
	if in.Cursor != "" {
		cursor, err := decodeEntryCursor(in.Cursor)
		if err != nil {
			return ListEntriesResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	entries, err := s.store.Entries().List(ctx, filter)
	if err != nil {
		return ListEntriesResult{}, mapEntryStoreError(err)
	}

	result := ListEntriesResult{Entries: entries}
	if len(entries) > limit {
		result.Entries = entries[:limit]
		last := result.Entries[len(result.Entries)-1]
		result.NextCursor = encodeTimeCursor(last.UpdatedAt, last.ID)
	}
	return result, nil
}

type PublishEntryInput struct {
	ActorID         uuid.UUID
	EntryID         uuid.UUID
	Type            domain.EntryType
	ExpectedVersion int64
	PublishedAt     *time.Time
}

func (s *Service) PublishEntry(ctx context.Context, in PublishEntryInput) (domain.Entry, error) {
	if in.ActorID == uuid.Nil {
		return domain.Entry{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Entry{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	now := s.clock.Now().UTC()
	publishedAt := now
	if in.PublishedAt != nil {
		publishedAt = in.PublishedAt.UTC()
	}

	var (
		updated  domain.Entry
		revision domain.Revision
	)
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		entry, err := store.Entries().GetForUpdate(ctx, in.EntryID)
		if err != nil {
			return err
		}
		if entry.Type != in.Type {
			return ports.ErrNotFound
		}
		if entry.Version != in.ExpectedVersion {
			return ports.ErrConflict
		}
		if entry.Status == domain.StatusArchived {
			return apperrors.Conflict("Archived content entry cannot be published")
		}

		draft, err := domain.NormalizeDraft(entry.Type, entry.Draft(), s.maxContentBytes)
		if err != nil {
			return err
		}
		if err := domain.ValidatePublish(draft); err != nil {
			return err
		}

		revisionID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		revision = domain.Revision{
			ID:           revisionID,
			EntryID:      entry.ID,
			Slug:         draft.Slug,
			Title:        draft.Title,
			Excerpt:      draft.Excerpt,
			Blocks:       draft.Blocks,
			SEO:          draft.SEO,
			CoverAssetID: draft.CoverAssetID,
			Tags:         draft.Tags,
			Featured:     draft.Featured,
			CreatedBy:    &in.ActorID,
			CreatedAt:    now,
		}
		revision, err = store.Revisions().Insert(ctx, revision)
		if err != nil {
			return err
		}

		updated, err = store.Entries().MarkPublished(ctx, entry.ID, in.ExpectedVersion, revision.ID, draft.Slug, publishedAt, now)
		return err
	})
	if err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}

	updated.HasUnpublishedChanges = false
	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionEntryPublished,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		EntryID:    updated.ID,
		RevisionID: revision.ID,
		Version:    updated.Version,
	})

	if publishedAt.After(now) {
		s.publish(ctx, ports.EntryScheduledEvent{
			EntryID:     updated.ID,
			Type:        updated.Type.String(),
			Slug:        revision.Slug,
			Revision:    revision.Number,
			PublishedAt: publishedAt,
			ActorID:     in.ActorID,
		})
	} else {
		s.publish(ctx, ports.EntryPublishedEvent{
			EntryID:     updated.ID,
			Type:        updated.Type.String(),
			Slug:        revision.Slug,
			Revision:    revision.Number,
			PublishedAt: publishedAt,
			ActorID:     in.ActorID,
		})
	}

	return updated, nil
}

type UnpublishEntryInput struct {
	ActorID         uuid.UUID
	EntryID         uuid.UUID
	Type            domain.EntryType
	ExpectedVersion int64
}

func (s *Service) UnpublishEntry(ctx context.Context, in UnpublishEntryInput) (domain.Entry, error) {
	if in.ActorID == uuid.Nil {
		return domain.Entry{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Entry{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	current, err := s.store.Entries().Get(ctx, in.EntryID)
	if err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}
	if current.Type != in.Type {
		return domain.Entry{}, apperrors.NotFound("Content entry not found")
	}
	if current.Status != domain.StatusPublished {
		return domain.Entry{}, apperrors.Conflict("Content entry is not published")
	}

	updated, err := s.store.Entries().ClearPublication(ctx, in.EntryID, in.ExpectedVersion, domain.StatusDraft, s.clock.Now().UTC())
	if err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}
	updated.HasUnpublishedChanges = updated.DraftChanged()

	slug, revision := current.PublishedSlug, publishedRevisionNumber(current)
	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionEntryUnpublished,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		EntryID: updated.ID,
		Version: updated.Version,
	})
	s.publish(ctx, ports.EntryUnpublishedEvent{
		EntryID:  updated.ID,
		Type:     updated.Type.String(),
		Slug:     slug,
		Revision: revision,
		Reason:   "unpublished",
		At:       updated.UpdatedAt,
		ActorID:  in.ActorID,
	})

	return updated, nil
}

type ArchiveEntryInput struct {
	ActorID         uuid.UUID
	EntryID         uuid.UUID
	Type            domain.EntryType
	ExpectedVersion int64
}

func (s *Service) ArchiveEntry(ctx context.Context, in ArchiveEntryInput) error {
	if in.ActorID == uuid.Nil {
		return apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return apperrors.PreconditionFailed("If-Match header is required")
	}

	current, err := s.store.Entries().Get(ctx, in.EntryID)
	if err != nil {
		return mapEntryStoreError(err)
	}
	if current.Type != in.Type {
		return apperrors.NotFound("Content entry not found")
	}

	updated, err := s.store.Entries().ClearPublication(ctx, in.EntryID, in.ExpectedVersion, domain.StatusArchived, s.clock.Now().UTC())
	if err != nil {
		return mapEntryStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionEntryArchived,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		EntryID: updated.ID,
		Version: updated.Version,
	})
	if current.Status == domain.StatusPublished {
		s.publish(ctx, ports.EntryUnpublishedEvent{
			EntryID:  updated.ID,
			Type:     updated.Type.String(),
			Slug:     current.PublishedSlug,
			Revision: publishedRevisionNumber(current),
			Reason:   "archived",
			At:       updated.UpdatedAt,
			ActorID:  in.ActorID,
		})
	}

	return nil
}

type UnarchiveEntryInput struct {
	ActorID         uuid.UUID
	EntryID         uuid.UUID
	Type            domain.EntryType
	ExpectedVersion int64
}

func (s *Service) UnarchiveEntry(ctx context.Context, in UnarchiveEntryInput) (domain.Entry, error) {
	if in.ActorID == uuid.Nil {
		return domain.Entry{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Entry{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	current, err := s.store.Entries().Get(ctx, in.EntryID)
	if err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}
	if current.Type != in.Type {
		return domain.Entry{}, apperrors.NotFound("Content entry not found")
	}
	if current.Status != domain.StatusArchived {
		return domain.Entry{}, apperrors.Conflict("Content entry is not archived")
	}

	updated, err := s.store.Entries().Unarchive(ctx, in.EntryID, in.ExpectedVersion, s.clock.Now().UTC())
	if err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}
	updated.HasUnpublishedChanges = updated.DraftChanged()

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionEntryUnarchived,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		EntryID: updated.ID,
		Version: updated.Version,
	})

	return updated, nil
}

type ListPublishedInput struct {
	Type     domain.EntryType
	Tag      string
	Featured *bool
	Limit    int
	Cursor   string
}

type ListPublishedResult struct {
	Entries    []domain.PublishedEntry
	NextCursor string
}

func (s *Service) ListPublished(ctx context.Context, in ListPublishedInput) (ListPublishedResult, error) {
	limit := normalizedLimit(in.Limit)

	filter := ports.PublishedListFilter{
		Type:  in.Type,
		Limit: limit + 1,
		Now:   s.clock.Now().UTC(),
	}
	if in.Type == domain.EntryTypeArticle {
		filter.Featured = in.Featured
	}
	if in.Type == domain.EntryTypeArticle && strings.TrimSpace(in.Tag) != "" {
		tag, err := domain.NormalizeTag(in.Tag)
		if err != nil {
			return ListPublishedResult{}, validationError(err)
		}
		filter.Tag = tag
	}
	if in.Cursor != "" {
		cursor, err := decodePublishedCursor(in.Cursor)
		if err != nil {
			return ListPublishedResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	entries, err := s.store.Entries().ListPublished(ctx, filter)
	if err != nil {
		return ListPublishedResult{}, mapEntryStoreError(err)
	}

	result := ListPublishedResult{Entries: entries}
	if len(entries) > limit {
		result.Entries = entries[:limit]
		last := result.Entries[len(result.Entries)-1]
		result.NextCursor = encodeTimeCursor(last.PublishedAt, last.EntryID)
	}
	return result, nil
}

const (
	DefaultPublishedRefsLimit = 200
	MaxPublishedRefsLimit     = 500
)

type PublishedRefsInput struct {
	Limit  int
	Cursor string
}

type PublishedRefsResult struct {
	Refs       []ports.PublishedRef
	NextCursor string
}

func (s *Service) PublishedRefs(ctx context.Context, in PublishedRefsInput) (PublishedRefsResult, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultPublishedRefsLimit
	}
	if limit > MaxPublishedRefsLimit {
		limit = MaxPublishedRefsLimit
	}

	filter := ports.PublishedRefFilter{
		Now:   s.clock.Now().UTC(),
		Limit: limit + 1,
	}
	if in.Cursor != "" {
		cursor, err := decodePublishedCursor(in.Cursor)
		if err != nil {
			return PublishedRefsResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	refs, err := s.store.Entries().ListPublishedRefs(ctx, filter)
	if err != nil {
		return PublishedRefsResult{}, mapEntryStoreError(err)
	}

	result := PublishedRefsResult{Refs: refs}
	if len(refs) > limit {
		result.Refs = refs[:limit]
		last := result.Refs[len(result.Refs)-1]
		result.NextCursor = encodeTimeCursor(last.PublishedAt, last.EntryID)
	}
	return result, nil
}

func (s *Service) GetPublished(ctx context.Context, entryType domain.EntryType, slug string) (domain.PublishedEntry, error) {
	normalized, err := domain.NormalizeSlug(slug)
	if err != nil {
		return domain.PublishedEntry{}, apperrors.NotFound("Content entry not found")
	}
	entry, err := s.store.Entries().GetPublished(ctx, entryType, normalized, s.clock.Now().UTC())
	if err != nil {
		return domain.PublishedEntry{}, mapEntryStoreError(err)
	}
	return entry, nil
}

func normalizedLimit(limit int) int {
	if limit <= 0 {
		return DefaultListLimit
	}
	if limit > MaxListLimit {
		return MaxListLimit
	}
	return limit
}

func publishedRevisionNumber(entry domain.Entry) int {
	if entry.Published == nil {
		return 0
	}
	return entry.Published.Number
}
