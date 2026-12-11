package application

import (
	"context"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

func (s *Service) HandleEvent(ctx context.Context, event events.Event) error {
	if event == nil {
		return fmt.Errorf("notifications: event is required")
	}

	eventName := strings.TrimSpace(event.EventName())
	if eventName == "" {
		return fmt.Errorf("notifications: event name is empty")
	}

	data, err := s.eventData(event)
	if err != nil {
		return err
	}

	rules, err := s.store.Rules().ListEnabledByEvent(ctx, eventName)
	if err != nil {
		return fmt.Errorf("notifications: list rules for %q: %w", eventName, err)
	}
	if len(rules) == 0 {
		return nil
	}

	now := s.clock.Now()
	errs := make([]error, 0, len(rules))
	for _, rule := range rules {
		if err := s.handleRule(ctx, rule, data, now); err != nil {
			s.logger(ctx).Error("notifications: handle rule failed",
				"event", eventName,
				"rule_id", rule.ID.String(),
				"error", err,
			)
			errs = append(errs, fmt.Errorf("rule %s: %w", rule.ID, err))
		}
	}
	return stderrors.Join(errs...)
}

func (s *Service) handleRule(ctx context.Context, rule domain.Rule, data map[string]any, now time.Time) error {
	template, compiled, err := s.loadTemplate(ctx, rule.TemplateKey)
	if err != nil {
		return err
	}

	recipients := s.ruleRecipients(ctx, rule, data)
	if len(recipients) == 0 {
		return fmt.Errorf("notifications: rule has no valid recipients")
	}

	replyTo := s.ruleReplyTo(ctx, rule, data)
	ruleID := rule.ID
	deliveries := make([]domain.Delivery, 0, len(recipients))
	for _, recipient := range recipients {
		rendered, err := s.render(template, compiled, data, rule.EventName, recipient, now)
		if err != nil {
			return err
		}

		id, err := uuid.NewV7()
		if err != nil {
			return err
		}

		delivery := domain.Delivery{
			ID:              id,
			RuleID:          &ruleID,
			RuleName:        rule.Name,
			EventName:       rule.EventName,
			TemplateKey:     template.Key,
			TemplateVersion: template.Version,
			Recipient:       recipient.Email,
			RecipientName:   recipient.Name,
			ReplyTo:         replyTo,
			Subject:         rendered.Subject,
			BodyText:        rendered.Text,
			BodyHTML:        rendered.HTML,
			Status:          domain.DeliveryPending,
			MaxAttempts:     s.maxAttempts,
			NextAttemptAt:   now,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := domain.ValidateDelivery(delivery); err != nil {
			return fmt.Errorf("notifications: invalid delivery: %w", err)
		}
		deliveries = append(deliveries, delivery)
	}

	if err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		for _, delivery := range deliveries {
			if _, err := store.Deliveries().Insert(ctx, delivery); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return fmt.Errorf("notifications: enqueue rule deliveries: %w", err)
	}
	return nil
}

func (s *Service) ruleRecipients(ctx context.Context, rule domain.Rule, data map[string]any) []domain.Address {
	recipients := make([]domain.Address, 0, len(rule.Recipients.Static)+len(rule.Recipients.EventPaths))
	seen := make(map[string]struct{}, cap(recipients))

	add := func(raw string) {
		address, err := domain.ParseAddress(raw)
		if err != nil {
			s.logger(ctx).Warn("notifications: skip invalid recipient",
				"rule_id", rule.ID.String(),
				"event", rule.EventName,
			)
			return
		}
		key := address.Key()
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		recipients = append(recipients, address)
	}

	for _, raw := range rule.Recipients.Static {
		add(raw)
	}
	for _, path := range rule.Recipients.EventPaths {
		values := domain.StringsAtPath(data, path)
		for _, value := range values {
			add(value)
		}
	}

	if len(recipients) > s.maxRecipients {
		s.logger(ctx).Warn("notifications: recipient limit exceeded",
			"rule_id", rule.ID.String(),
			"event", rule.EventName,
		)
		return nil
	}
	return recipients
}

func (s *Service) ruleReplyTo(ctx context.Context, rule domain.Rule, data map[string]any) string {
	if rule.ReplyToPath == "" {
		return ""
	}
	value, ok := domain.StringAtPath(data, rule.ReplyToPath)
	if !ok {
		return ""
	}
	address, err := domain.ParseAddress(value)
	if err != nil {
		s.logger(ctx).Warn("notifications: skip invalid reply-to",
			"rule_id", rule.ID.String(),
			"event", rule.EventName,
			"path", rule.ReplyToPath,
		)
		return ""
	}
	return address.String()
}
