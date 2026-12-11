package application

import (
	"context"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

type ListRevisionsInput struct {
	Type    domain.EntryType
	EntryID uuid.UUID
	Limit   int
	Cursor  string
}

type ListRevisionsResult struct {
	Revisions  []domain.Revision
	NextCursor string
}

func (s *Service) ListRevisions(ctx context.Context, in ListRevisionsInput) (ListRevisionsResult, error) {
	if _, err := s.GetEntry(ctx, in.Type, in.EntryID); err != nil {
		return ListRevisionsResult{}, err
	}
	limit := normalizedLimit(in.Limit)

	filter := ports.RevisionListFilter{EntryID: in.EntryID, Limit: limit + 1}
	if in.Cursor != "" {
		cursor, err := decodeRevisionCursor(in.Cursor)
		if err != nil {
			return ListRevisionsResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	revisions, err := s.store.Revisions().List(ctx, filter)
	if err != nil {
		return ListRevisionsResult{}, mapRevisionStoreError(err)
	}

	result := ListRevisionsResult{Revisions: revisions}
	if len(revisions) > limit {
		result.Revisions = revisions[:limit]
		last := result.Revisions[len(result.Revisions)-1]
		result.NextCursor = encodeRevisionCursor(last.Number)
	}
	return result, nil
}

func (s *Service) GetRevision(ctx context.Context, entryType domain.EntryType, entryID, revisionID uuid.UUID) (domain.Revision, error) {
	if _, err := s.GetEntry(ctx, entryType, entryID); err != nil {
		return domain.Revision{}, err
	}
	revision, err := s.store.Revisions().Get(ctx, entryID, revisionID)
	if err != nil {
		return domain.Revision{}, mapRevisionStoreError(err)
	}
	return revision, nil
}

type RestoreRevisionInput struct {
	ActorID         uuid.UUID
	Type            domain.EntryType
	EntryID         uuid.UUID
	RevisionID      uuid.UUID
	ExpectedVersion int64
}

func (s *Service) RestoreRevision(ctx context.Context, in RestoreRevisionInput) (domain.Entry, error) {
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
		return domain.Entry{}, apperrors.Conflict("Archived content entry cannot be restored")
	}

	revision, err := s.store.Revisions().Get(ctx, in.EntryID, in.RevisionID)
	if err != nil {
		return domain.Entry{}, mapRevisionStoreError(err)
	}

	updated, err := s.store.Entries().UpdateDraft(ctx, in.EntryID, in.ExpectedVersion, revision.Draft(), s.clock.Now().UTC())
	if err != nil {
		return domain.Entry{}, mapEntryStoreError(err)
	}
	updated.HasUnpublishedChanges = updated.DraftChanged()

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionEntryRevisionRestored,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		EntryID:    updated.ID,
		RevisionID: revision.ID,
		Version:    updated.Version,
	})

	return updated, nil
}
