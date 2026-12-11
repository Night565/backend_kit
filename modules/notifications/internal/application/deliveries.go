package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type ListDeliveriesInput struct {
	Limit     int
	Cursor    string
	Status    string
	EventName string
	RuleID    *uuid.UUID
	From      *time.Time
	To        *time.Time
}

type ListDeliveriesResult struct {
	Deliveries []domain.Delivery
	NextCursor string
}

func (s *Service) ListDeliveries(ctx context.Context, in ListDeliveriesInput) (ListDeliveriesResult, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	filter := ports.DeliveryListFilter{
		Limit:     limit + 1,
		EventName: strings.TrimSpace(in.EventName),
		RuleID:    in.RuleID,
		From:      in.From,
		To:        in.To,
	}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		status, err := domain.ParseDeliveryStatus(raw)
		if err != nil {
			return ListDeliveriesResult{}, apperrors.Validation(apperrors.Detail{Field: "status", Code: "oneof"})
		}
		filter.Status = status
	}
	if in.Cursor != "" {
		cursor, err := decodeDeliveryCursor(in.Cursor)
		if err != nil {
			return ListDeliveriesResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	deliveries, err := s.store.Deliveries().List(ctx, filter)
	if err != nil {
		return ListDeliveriesResult{}, mapDeliveryError(err, "Delivery not found")
	}

	result := ListDeliveriesResult{Deliveries: deliveries}
	if len(deliveries) > limit {
		result.Deliveries = deliveries[:limit]
		last := result.Deliveries[len(result.Deliveries)-1]
		result.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return result, nil
}

func (s *Service) GetDelivery(ctx context.Context, id uuid.UUID) (domain.Delivery, error) {
	delivery, err := s.store.Deliveries().Get(ctx, id)
	if err != nil {
		return domain.Delivery{}, mapDeliveryError(err, "Delivery not found")
	}
	return delivery, nil
}

type RetryDeliveryInput struct {
	ActorID    uuid.UUID
	DeliveryID uuid.UUID
}

func (s *Service) RetryDelivery(ctx context.Context, in RetryDeliveryInput) (domain.Delivery, error) {
	if in.ActorID == uuid.Nil {
		return domain.Delivery{}, apperrors.Unauthorized("Authentication required")
	}

	delivery, err := s.store.Deliveries().Retry(ctx, in.DeliveryID, s.clock.Now(), s.maxAttempts)
	if err != nil {
		return domain.Delivery{}, mapDeliveryError(err, "Delivery not found")
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionDeliveryRetried,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		DeliveryID: delivery.ID,
	})
	return delivery, nil
}
