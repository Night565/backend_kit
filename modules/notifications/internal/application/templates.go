package application

import (
	"context"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type CreateTemplateInput struct {
	ActorID  uuid.UUID
	Key      string
	Name     string
	Subject  string
	TextBody string
	HTMLBody string
}

func (s *Service) CreateTemplate(ctx context.Context, in CreateTemplateInput) (domain.Template, error) {
	if in.ActorID == uuid.Nil {
		return domain.Template{}, apperrors.Unauthorized("Authentication required")
	}

	template, err := domain.NormalizeTemplate(domain.Template{
		Key:      in.Key,
		Name:     in.Name,
		Subject:  in.Subject,
		TextBody: in.TextBody,
		HTMLBody: in.HTMLBody,
	})
	if err != nil {
		return domain.Template{}, validationError(err)
	}
	if err := s.checkTemplateSize(template); err != nil {
		return domain.Template{}, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return domain.Template{}, apperrors.Internal(err)
	}
	now := s.clock.Now()
	template.ID = id
	template.Version = 1
	template.CreatedAt = now
	template.UpdatedAt = now

	if err := s.store.Templates().Insert(ctx, template); err != nil {
		return domain.Template{}, mapTemplateError(err, "Template not found")
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionTemplateCreated,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		TemplateID: template.ID,
		Version:    template.Version,
	})
	return template, nil
}

type UpdateTemplateInput struct {
	ActorID         uuid.UUID
	TemplateID      uuid.UUID
	ExpectedVersion int64
	Name            string
	Subject         string
	TextBody        string
	HTMLBody        string
}

func (s *Service) UpdateTemplate(ctx context.Context, in UpdateTemplateInput) (domain.Template, error) {
	if in.ActorID == uuid.Nil {
		return domain.Template{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Template{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	current, err := s.store.Templates().Get(ctx, in.TemplateID)
	if err != nil {
		return domain.Template{}, mapTemplateError(err, "Template not found")
	}

	template, err := domain.NormalizeTemplate(domain.Template{
		ID:       current.ID,
		Key:      current.Key,
		Name:     in.Name,
		Subject:  in.Subject,
		TextBody: in.TextBody,
		HTMLBody: in.HTMLBody,
	})
	if err != nil {
		return domain.Template{}, validationError(err)
	}
	if err := s.checkTemplateSize(template); err != nil {
		return domain.Template{}, err
	}
	template.UpdatedAt = s.clock.Now()

	updated, err := s.store.Templates().Update(ctx, template, in.ExpectedVersion)
	if err != nil {
		return domain.Template{}, mapTemplateError(err, "Template not found")
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionTemplateUpdated,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		TemplateID: updated.ID,
		Version:    updated.Version,
	})
	return updated, nil
}

type DeleteTemplateInput struct {
	ActorID         uuid.UUID
	TemplateID      uuid.UUID
	ExpectedVersion int64
}

func (s *Service) DeleteTemplate(ctx context.Context, in DeleteTemplateInput) error {
	if in.ActorID == uuid.Nil {
		return apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return apperrors.PreconditionFailed("If-Match header is required")
	}

	if err := s.store.Templates().Delete(ctx, in.TemplateID, in.ExpectedVersion); err != nil {
		return mapTemplateError(err, "Template not found")
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionTemplateDeleted,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		TemplateID: in.TemplateID,
		Version:    in.ExpectedVersion,
	})
	return nil
}

func (s *Service) GetTemplate(ctx context.Context, id uuid.UUID) (domain.Template, error) {
	template, err := s.store.Templates().Get(ctx, id)
	if err != nil {
		return domain.Template{}, mapTemplateError(err, "Template not found")
	}
	return template, nil
}

type ListTemplatesInput struct {
	Limit  int
	Cursor string
}

type ListTemplatesResult struct {
	Templates  []domain.Template
	NextCursor string
}

func (s *Service) ListTemplates(ctx context.Context, in ListTemplatesInput) (ListTemplatesResult, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	filter := ports.TemplateListFilter{Limit: limit + 1}
	if in.Cursor != "" {
		cursor, err := decodeTemplateCursor(in.Cursor)
		if err != nil {
			return ListTemplatesResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	templates, err := s.store.Templates().List(ctx, filter)
	if err != nil {
		return ListTemplatesResult{}, mapTemplateError(err, "Template not found")
	}

	result := ListTemplatesResult{Templates: templates}
	if len(templates) > limit {
		result.Templates = templates[:limit]
		last := result.Templates[len(result.Templates)-1]
		result.NextCursor = encodeCursor(last.UpdatedAt, last.ID)
	}
	return result, nil
}

type PreviewTemplateInput struct {
	TemplateID uuid.UUID
	Data       map[string]any
}

func (s *Service) PreviewTemplate(ctx context.Context, in PreviewTemplateInput) (domain.Rendered, error) {
	template, err := s.store.Templates().Get(ctx, in.TemplateID)
	if err != nil {
		return domain.Rendered{}, mapTemplateError(err, "Template not found")
	}
	compiled, err := domain.CompileTemplate(template)
	if err != nil {
		return domain.Rendered{}, apperrors.Internal(err)
	}

	data, err := s.normalizeData(in.Data)
	if err != nil {
		return domain.Rendered{}, err
	}

	rendered, err := s.render(template, compiled, data, "notification.preview", domain.Address{}, s.clock.Now())
	if err != nil {
		return domain.Rendered{}, validationError(err)
	}
	return rendered, nil
}

type TestTemplateInput struct {
	ActorID    uuid.UUID
	TemplateID uuid.UUID
	To         []domain.Address
	Data       map[string]any
}

func (s *Service) TestTemplate(ctx context.Context, in TestTemplateInput) ([]uuid.UUID, error) {
	if in.ActorID == uuid.Nil {
		return nil, apperrors.Unauthorized("Authentication required")
	}

	template, err := s.store.Templates().Get(ctx, in.TemplateID)
	if err != nil {
		return nil, mapTemplateError(err, "Template not found")
	}
	if len(in.To) == 0 {
		return nil, apperrors.Validation(apperrors.Detail{Field: "to", Code: "required"})
	}

	ids, err := s.Enqueue(ctx, EnqueueInput{
		TemplateKey: template.Key,
		To:          in.To,
		Data:        in.Data,
		EventName:   "notification.test",
	})
	if err != nil {
		return nil, err
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionDeliveryTested,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		TemplateID: template.ID,
	})
	return ids, nil
}

func (s *Service) checkTemplateSize(template domain.Template) error {
	if len(template.TextBody) > s.maxTemplateBytes {
		return apperrors.Validation(apperrors.Detail{Field: "text_body", Code: "max"})
	}
	if len(template.HTMLBody) > s.maxTemplateBytes {
		return apperrors.Validation(apperrors.Detail{Field: "html_body", Code: "max"})
	}
	return nil
}
