package application

import (
	"context"
	stderrors "errors"
	"strings"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/seo/internal/application/ports"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

type CreateRedirectInput struct {
	ActorID uuid.UUID
	Draft   domain.RedirectDraft
}

func (s *Service) CreateRedirect(ctx context.Context, in CreateRedirectInput) (domain.Redirect, error) {
	if in.ActorID == uuid.Nil {
		return domain.Redirect{}, apperrors.Unauthorized("Authentication required")
	}

	draft, err := domain.NormalizeRedirect(in.Draft)
	if err != nil {
		return domain.Redirect{}, validationError(err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return domain.Redirect{}, apperrors.Internal(err)
	}
	now := s.clock.Now().UTC()
	redirect := domain.Redirect{
		ID:         id,
		FromPath:   draft.FromPath,
		ToPath:     draft.ToPath,
		MatchType:  draft.MatchType,
		StatusCode: draft.StatusCode,
		Enabled:    draft.Enabled,
		Version:    1,
		CreatedBy:  &in.ActorID,
		UpdatedBy:  &in.ActorID,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.store.Redirects().Insert(ctx, redirect); err != nil {
		return domain.Redirect{}, mapRedirectStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionRedirectCreated,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		RedirectID: redirect.ID,
		Version:    redirect.Version,
	})
	return redirect, nil
}

type UpdateRedirectInput struct {
	ActorID         uuid.UUID
	RedirectID      uuid.UUID
	ExpectedVersion int64
	Draft           domain.RedirectDraft
}

func (s *Service) UpdateRedirect(ctx context.Context, in UpdateRedirectInput) (domain.Redirect, error) {
	if in.ActorID == uuid.Nil {
		return domain.Redirect{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Redirect{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	draft, err := domain.NormalizeRedirect(in.Draft)
	if err != nil {
		return domain.Redirect{}, validationError(err)
	}

	updated, err := s.store.Redirects().Update(ctx, domain.Redirect{
		ID:         in.RedirectID,
		FromPath:   draft.FromPath,
		ToPath:     draft.ToPath,
		MatchType:  draft.MatchType,
		StatusCode: draft.StatusCode,
		Enabled:    draft.Enabled,
		UpdatedBy:  &in.ActorID,
		UpdatedAt:  s.clock.Now().UTC(),
	}, in.ExpectedVersion)
	if err != nil {
		return domain.Redirect{}, mapRedirectStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionRedirectUpdated,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		RedirectID: updated.ID,
		Version:    updated.Version,
	})
	return updated, nil
}

type DeleteRedirectInput struct {
	ActorID         uuid.UUID
	RedirectID      uuid.UUID
	ExpectedVersion int64
}

func (s *Service) DeleteRedirect(ctx context.Context, in DeleteRedirectInput) error {
	if in.ActorID == uuid.Nil {
		return apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return apperrors.PreconditionFailed("If-Match header is required")
	}
	if err := s.store.Redirects().Delete(ctx, in.RedirectID, in.ExpectedVersion); err != nil {
		return mapRedirectStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionRedirectDeleted,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		RedirectID: in.RedirectID,
		Version:    in.ExpectedVersion,
	})
	return nil
}

func (s *Service) GetRedirect(ctx context.Context, id uuid.UUID) (domain.Redirect, error) {
	redirect, err := s.store.Redirects().Get(ctx, id)
	if err != nil {
		return domain.Redirect{}, mapRedirectStoreError(err)
	}
	return redirect, nil
}

type ListRedirectsInput struct {
	Query     string
	Enabled   *bool
	MatchType string
	Limit     int
	Cursor    string
}

type ListRedirectsResult struct {
	Redirects  []domain.Redirect
	NextCursor string
}

func (s *Service) ListRedirects(ctx context.Context, in ListRedirectsInput) (ListRedirectsResult, error) {
	limit := normalizedLimit(in.Limit)
	filter := ports.RedirectListFilter{
		Limit:   limit + 1,
		Enabled: in.Enabled,
	}

	query := strings.TrimSpace(in.Query)
	if len([]rune(query)) > 128 {
		return ListRedirectsResult{}, apperrors.Validation(apperrors.Detail{Field: "q", Code: "max"})
	}
	filter.Query = query

	if strings.TrimSpace(in.MatchType) != "" {
		matchType, err := domain.ParseMatchType(in.MatchType)
		if err != nil {
			return ListRedirectsResult{}, validationError(err)
		}
		filter.MatchType = &matchType
	}

	if in.Cursor != "" {
		createdAt, id, err := decodeTimeCursor(in.Cursor)
		if err != nil {
			return ListRedirectsResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = ports.RedirectCursor{CreatedAt: createdAt, ID: id}
	}

	redirects, err := s.store.Redirects().List(ctx, filter)
	if err != nil {
		return ListRedirectsResult{}, mapRedirectStoreError(err)
	}

	result := ListRedirectsResult{Redirects: redirects}
	if len(redirects) > limit {
		result.Redirects = redirects[:limit]
		last := result.Redirects[len(result.Redirects)-1]
		result.NextCursor = encodeTimeCursor(last.CreatedAt, last.ID)
	}
	return result, nil
}

type ResolvedRedirect struct {
	Redirect domain.Redirect
	Location string
}

func (s *Service) ResolveRedirect(ctx context.Context, rawPath string) (ResolvedRedirect, bool, error) {
	path, err := domain.NormalizePath(rawPath, "path")
	if err != nil {
		return ResolvedRedirect{}, false, validationError(err)
	}

	redirect, err := s.store.Redirects().Resolve(ctx, domain.MatchCandidates(path))
	if err != nil {
		if stderrors.Is(err, ports.ErrNotFound) {
			return ResolvedRedirect{}, false, nil
		}
		return ResolvedRedirect{}, false, apperrors.Internal(err)
	}
	return ResolvedRedirect{Redirect: redirect, Location: redirect.Location(path)}, true, nil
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
