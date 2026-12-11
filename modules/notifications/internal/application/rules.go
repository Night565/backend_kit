package application

import (
	"context"
	stderrors "errors"
	"strings"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type CreateRuleInput struct {
	ActorID     uuid.UUID
	Name        string
	EventName   string
	TemplateKey string
	Enabled     *bool
	Recipients  domain.Recipients
	ReplyToPath string
}

func (s *Service) CreateRule(ctx context.Context, in CreateRuleInput) (domain.Rule, error) {
	if in.ActorID == uuid.Nil {
		return domain.Rule{}, apperrors.Unauthorized("Authentication required")
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	rule, err := domain.NormalizeRule(domain.Rule{
		Name:        in.Name,
		EventName:   in.EventName,
		TemplateKey: in.TemplateKey,
		Enabled:     enabled,
		Recipients:  in.Recipients,
		ReplyToPath: in.ReplyToPath,
	})
	if err != nil {
		return domain.Rule{}, validationError(err)
	}

	if err := s.requireTemplate(ctx, rule.TemplateKey); err != nil {
		return domain.Rule{}, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return domain.Rule{}, apperrors.Internal(err)
	}
	now := s.clock.Now()
	rule.ID = id
	rule.Version = 1
	rule.CreatedAt = now
	rule.UpdatedAt = now

	if err := s.store.Rules().Insert(ctx, rule); err != nil {
		return domain.Rule{}, mapRuleError(err, "Rule not found")
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionRuleCreated,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		RuleID:  rule.ID,
		Version: rule.Version,
	})
	return rule, nil
}

type UpdateRuleInput struct {
	ActorID         uuid.UUID
	RuleID          uuid.UUID
	ExpectedVersion int64
	Name            string
	EventName       string
	TemplateKey     string
	Enabled         bool
	Recipients      domain.Recipients
	ReplyToPath     string
}

func (s *Service) UpdateRule(ctx context.Context, in UpdateRuleInput) (domain.Rule, error) {
	if in.ActorID == uuid.Nil {
		return domain.Rule{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Rule{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	rule, err := domain.NormalizeRule(domain.Rule{
		ID:          in.RuleID,
		Name:        in.Name,
		EventName:   in.EventName,
		TemplateKey: in.TemplateKey,
		Enabled:     in.Enabled,
		Recipients:  in.Recipients,
		ReplyToPath: in.ReplyToPath,
	})
	if err != nil {
		return domain.Rule{}, validationError(err)
	}

	if err := s.requireTemplate(ctx, rule.TemplateKey); err != nil {
		return domain.Rule{}, err
	}
	rule.UpdatedAt = s.clock.Now()

	updated, err := s.store.Rules().Update(ctx, rule, in.ExpectedVersion)
	if err != nil {
		return domain.Rule{}, mapRuleError(err, "Rule not found")
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionRuleUpdated,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		RuleID:  updated.ID,
		Version: updated.Version,
	})
	return updated, nil
}

type DeleteRuleInput struct {
	ActorID         uuid.UUID
	RuleID          uuid.UUID
	ExpectedVersion int64
}

func (s *Service) DeleteRule(ctx context.Context, in DeleteRuleInput) error {
	if in.ActorID == uuid.Nil {
		return apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return apperrors.PreconditionFailed("If-Match header is required")
	}

	if err := s.store.Rules().Delete(ctx, in.RuleID, in.ExpectedVersion); err != nil {
		return mapRuleError(err, "Rule not found")
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  ports.ActionRuleDeleted,
		Outcome: ports.AuditOutcomeSuccess,
		ActorID: in.ActorID,
		RuleID:  in.RuleID,
		Version: in.ExpectedVersion,
	})
	return nil
}

func (s *Service) GetRule(ctx context.Context, id uuid.UUID) (domain.Rule, error) {
	rule, err := s.store.Rules().Get(ctx, id)
	if err != nil {
		return domain.Rule{}, mapRuleError(err, "Rule not found")
	}
	return rule, nil
}

type ListRulesInput struct {
	Limit     int
	Cursor    string
	EventName string
	Enabled   *bool
}

type ListRulesResult struct {
	Rules      []domain.Rule
	NextCursor string
}

func (s *Service) ListRules(ctx context.Context, in ListRulesInput) (ListRulesResult, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	filter := ports.RuleListFilter{
		Limit:     limit + 1,
		EventName: strings.TrimSpace(in.EventName),
		Enabled:   in.Enabled,
	}
	if in.Cursor != "" {
		cursor, err := decodeRuleCursor(in.Cursor)
		if err != nil {
			return ListRulesResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	rules, err := s.store.Rules().List(ctx, filter)
	if err != nil {
		return ListRulesResult{}, mapRuleError(err, "Rule not found")
	}

	result := ListRulesResult{Rules: rules}
	if len(rules) > limit {
		result.Rules = rules[:limit]
		last := result.Rules[len(result.Rules)-1]
		result.NextCursor = encodeCursor(last.UpdatedAt, last.ID)
	}
	return result, nil
}

func (s *Service) requireTemplate(ctx context.Context, key string) error {
	if _, err := s.store.Templates().GetByKey(ctx, key); err != nil {
		if stderrors.Is(err, ports.ErrNotFound) {
			return apperrors.Validation(apperrors.Detail{Field: "template_key", Code: "not_found"})
		}
		return mapTemplateError(err, "Template not found")
	}
	return nil
}
