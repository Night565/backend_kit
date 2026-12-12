package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type PaymentUpdateInput struct {
	OrderID   uuid.UUID
	Status    domain.PaymentStatus
	Reference string
	Amount    int64
	At        time.Time
}

func (s *Service) UpdatePayment(ctx context.Context, in PaymentUpdateInput) (domain.Order, error) {
	if in.OrderID == uuid.Nil {
		return domain.Order{}, apperrors.NotFound("Order not found")
	}
	if in.Status != domain.PaymentPaid && in.Status != domain.PaymentRefunded {
		return domain.Order{}, apperrors.Validation(apperrors.Detail{Field: "status", Code: "oneof"})
	}
	reference := strings.TrimSpace(in.Reference)
	if reference == "" {
		return domain.Order{}, apperrors.Validation(apperrors.Detail{Field: "reference", Code: "required"})
	}
	if len(reference) > 200 {
		return domain.Order{}, apperrors.Validation(apperrors.Detail{Field: "reference", Code: "max"})
	}

	order, err := s.store.Orders().GetByID(ctx, in.OrderID)
	if err != nil {
		return domain.Order{}, mapStoreError(err)
	}
	if in.Status == domain.PaymentPaid && order.PaymentReference != nil && *order.PaymentReference == reference {
		if err := s.loadItems(ctx, &order); err != nil {
			return domain.Order{}, err
		}
		return order, nil
	}
	if in.Status == domain.PaymentRefunded && order.RefundReference != nil && *order.RefundReference == reference {
		if err := s.loadItems(ctx, &order); err != nil {
			return domain.Order{}, err
		}
		return order, nil
	}
	if in.Status == domain.PaymentPaid && order.PaymentStatus == domain.PaymentPaid {
		return domain.Order{}, apperrors.Conflict("Order is already paid")
	}
	if in.Status == domain.PaymentRefunded && order.PaymentStatus == domain.PaymentRefunded {
		return domain.Order{}, apperrors.Conflict("Order is already refunded")
	}
	if !order.PaymentStatus.CanTransitionTo(in.Status) {
		return domain.Order{}, apperrors.Conflict("Payment status transition is not allowed")
	}
	if in.Status == domain.PaymentPaid && order.Status == domain.StatusCancelled {
		return domain.Order{}, apperrors.Conflict("Cancelled order cannot be paid")
	}
	if in.Amount != order.Totals.TotalAmount {
		return domain.Order{}, apperrors.Validation(apperrors.Detail{Field: "amount", Code: "invalid"})
	}

	now := in.At.UTC()
	if now.IsZero() {
		now = s.clock.Now().UTC()
	}
	from := order.PaymentStatus
	order.PaymentStatus = in.Status
	switch in.Status {
	case domain.PaymentPaid:
		order.PaymentReference = &reference
		order.PaidAt = &now
	case domain.PaymentRefunded:
		order.RefundReference = &reference
		order.RefundedAt = &now
	}
	order.UpdatedAt = now
	order.Version++

	history, err := changeHistory(order.ID, "payment_changed", nil, nil, &from, &order.PaymentStatus, "payment", uuid.Nil, "", now)
	if err != nil {
		return domain.Order{}, apperrors.Internal(err)
	}
	if err := s.save(ctx, order, order.Version-1, history); err != nil {
		return domain.Order{}, err
	}
	if err := s.loadItems(ctx, &order); err != nil {
		return domain.Order{}, err
	}
	order.History = []domain.HistoryEntry{history}
	s.publish(ctx, paymentChangedEvent(order, from, now))
	return order, nil
}
