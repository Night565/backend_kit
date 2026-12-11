package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

type CreateFormInput struct {
	ActorID     uuid.UUID
	Slug        string
	Title       string
	Description string
	Status      string
	Fields      []domain.Field
	Settings    domain.Settings
}

func (s *Service) CreateForm(ctx context.Context, in CreateFormInput) (domain.Form, error) {
	if in.ActorID == uuid.Nil {
		return domain.Form{}, apperrors.Unauthorized("Authentication required")
	}

	status := domain.StatusDraft
	if strings.TrimSpace(in.Status) != "" {
		parsed, err := domain.ParseStatus(in.Status)
		if err != nil {
			return domain.Form{}, validationError(err)
		}
		status = parsed
	}

	form, err := domain.NormalizeForm(domain.Form{
		Slug:        in.Slug,
		Title:       in.Title,
		Description: in.Description,
		Status:      status,
		Fields:      in.Fields,
		Settings:    in.Settings,
	})
	if err != nil {
		return domain.Form{}, validationError(err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return domain.Form{}, apperrors.Internal(err)
	}
	now := s.clock.Now()
	form.ID = id
	form.Version = 1
	form.CreatedAt = now
	form.UpdatedAt = now

	if err := s.store.Forms().Insert(ctx, form); err != nil {
		return domain.Form{}, mapFormStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionFormCreated,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		FormID:  form.ID,
		Version: form.Version,
	})

	return form, nil
}

type UpdateFormInput struct {
	ActorID         uuid.UUID
	FormID          uuid.UUID
	ExpectedVersion int64
	Slug            string
	Title           string
	Description     string
	Status          string
	Fields          []domain.Field
	Settings        domain.Settings
}

func (s *Service) UpdateForm(ctx context.Context, in UpdateFormInput) (domain.Form, error) {
	if in.ActorID == uuid.Nil {
		return domain.Form{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Form{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	status, err := domain.ParseStatus(in.Status)
	if err != nil {
		return domain.Form{}, validationError(err)
	}

	form, err := domain.NormalizeForm(domain.Form{
		ID:          in.FormID,
		Slug:        in.Slug,
		Title:       in.Title,
		Description: in.Description,
		Status:      status,
		Fields:      in.Fields,
		Settings:    in.Settings,
	})
	if err != nil {
		return domain.Form{}, validationError(err)
	}
	form.UpdatedAt = s.clock.Now()

	updated, err := s.store.Forms().Update(ctx, form, in.ExpectedVersion)
	if err != nil {
		return domain.Form{}, mapFormStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionFormUpdated,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		FormID:  updated.ID,
		Version: updated.Version,
	})

	return updated, nil
}

type ArchiveFormInput struct {
	ActorID         uuid.UUID
	FormID          uuid.UUID
	ExpectedVersion int64
}

func (s *Service) ArchiveForm(ctx context.Context, in ArchiveFormInput) error {
	if in.ActorID == uuid.Nil {
		return apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return apperrors.PreconditionFailed("If-Match header is required")
	}

	form, err := s.store.Forms().Archive(ctx, in.FormID, in.ExpectedVersion, s.clock.Now())
	if err != nil {
		return mapFormStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionFormArchived,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		FormID:  form.ID,
		Version: form.Version,
	})
	return nil
}

type ListFormsInput struct {
	Limit  int
	Cursor string
}

type ListFormsResult struct {
	Forms      []domain.Form
	NextCursor string
}

func (s *Service) ListForms(ctx context.Context, in ListFormsInput) (ListFormsResult, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	filter := ports.FormListFilter{Limit: limit + 1}
	if in.Cursor != "" {
		cursor, err := decodeFormCursor(in.Cursor)
		if err != nil {
			return ListFormsResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	forms, err := s.store.Forms().List(ctx, filter)
	if err != nil {
		return ListFormsResult{}, mapFormStoreError(err)
	}

	result := ListFormsResult{Forms: forms}
	if len(forms) > limit {
		result.Forms = forms[:limit]
		last := result.Forms[len(result.Forms)-1]
		result.NextCursor = encodeCursor(last.UpdatedAt, last.ID)
	}
	return result, nil
}

func (s *Service) GetForm(ctx context.Context, id uuid.UUID) (domain.Form, error) {
	form, err := s.store.Forms().Get(ctx, id)
	if err != nil {
		return domain.Form{}, mapFormStoreError(err)
	}
	return form, nil
}

func (s *Service) GetPublicForm(ctx context.Context, slug string) (domain.Form, error) {
	normalized, err := domain.NormalizeSlug(slug)
	if err != nil {
		return domain.Form{}, apperrors.NotFound("Form not found")
	}

	form, err := s.store.Forms().GetBySlug(ctx, normalized)
	if err != nil {
		return domain.Form{}, mapFormStoreError(err)
	}
	if !form.Active() {
		return domain.Form{}, apperrors.NotFound("Form not found")
	}
	return form, nil
}
