package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type EnqueueInput struct {
	TemplateKey string
	To          []domain.Address
	ReplyTo     *domain.Address
	Data        map[string]any
	EventName   string
	DedupeKey   string
}

func (s *Service) Enqueue(ctx context.Context, in EnqueueInput) ([]uuid.UUID, error) {
	key, err := domain.NormalizeTemplateKey(in.TemplateKey)
	if err != nil {
		return nil, validationError(err)
	}

	recipients, err := s.normalizeRecipients(in.To)
	if err != nil {
		return nil, err
	}

	eventName := strings.TrimSpace(in.EventName)
	if eventName == "" {
		eventName = "notification.direct"
	}
	eventName, err = domain.NormalizeEventName(eventName)
	if err != nil {
		return nil, validationError(err)
	}
	if len(in.DedupeKey) > 256 {
		return nil, apperrors.Validation(apperrors.Detail{Field: "dedupe_key", Code: "max"})
	}

	data, err := s.normalizeData(in.Data)
	if err != nil {
		return nil, err
	}

	template, compiled, err := s.loadTemplate(ctx, key)
	if err != nil {
		return nil, err
	}

	replyTo := ""
	if in.ReplyTo != nil {
		address, err := domain.ParseAddress(in.ReplyTo.String())
		if err != nil {
			return nil, apperrors.Validation(apperrors.Detail{Field: "reply_to", Code: "email"})
		}
		replyTo = address.String()
	}

	now := s.clock.Now()
	deliveries := make([]domain.Delivery, 0, len(recipients))
	for _, recipient := range recipients {
		rendered, err := s.render(template, compiled, data, eventName, recipient, now)
		if err != nil {
			return nil, validationError(err)
		}

		id, err := uuid.NewV7()
		if err != nil {
			return nil, apperrors.Internal(err)
		}

		dedupeKey := ""
		if in.DedupeKey != "" {
			dedupeKey = strings.TrimSpace(in.DedupeKey) + ":" + recipient.Key()
		}

		delivery := domain.Delivery{
			ID:              id,
			RuleName:        "direct",
			EventName:       eventName,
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
			DedupeKey:       dedupeKey,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := domain.ValidateDelivery(delivery); err != nil {
			return nil, apperrors.Internal(err)
		}
		deliveries = append(deliveries, delivery)
	}

	ids := make([]uuid.UUID, 0, len(deliveries))
	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		for _, delivery := range deliveries {
			inserted, err := store.Deliveries().Insert(ctx, delivery)
			if err != nil {
				return err
			}
			if inserted {
				ids = append(ids, delivery.ID)
			}
		}
		return nil
	})
	if err != nil {
		return nil, apperrors.Internal(err)
	}
	return ids, nil
}

func (s *Service) normalizeRecipients(to []domain.Address) ([]domain.Address, error) {
	if len(to) == 0 {
		return nil, apperrors.Validation(apperrors.Detail{Field: "to", Code: "required"})
	}
	if len(to) > s.maxRecipients {
		return nil, apperrors.Validation(apperrors.Detail{Field: "to", Code: "max"})
	}

	recipients := make([]domain.Address, 0, len(to))
	seen := make(map[string]struct{}, len(to))
	for _, recipient := range to {
		if !recipient.Valid() {
			return nil, apperrors.Validation(apperrors.Detail{Field: "to", Code: "email"})
		}
		key := recipient.Key()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		recipients = append(recipients, recipient)
	}
	return recipients, nil
}
