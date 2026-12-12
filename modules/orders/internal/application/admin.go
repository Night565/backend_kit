package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type AdminUpdateInput struct {
	OrderID          uuid.UUID
	ActorID          uuid.UUID
	ExpectedVersion  int64
	Status           *domain.Status
	PaymentStatus    *domain.PaymentStatus
	PaymentReference *string
	Comment          string
}

func (s *Service) AdminUpdate(ctx context.Context, in AdminUpdateInput) (domain.Order, error) {
	if in.OrderID == uuid.Nil {
		return domain.Order{}, apperrors.NotFound("Order not found")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Order{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	order, err := s.store.Orders().GetByID(ctx, in.OrderID)
	if err != nil {
		return domain.Order{}, mapStoreError(err)
	}
	if order.Version != in.ExpectedVersion {
		return domain.Order{}, apperrors.PreconditionFailed("Order was changed by another request")
	}

	comment, err := domain.NormalizeText(in.Comment, domain.MaxCommentLength, "comment")
	if err != nil {
		return domain.Order{}, validationError(err)
	}

	now := s.clock.Now().UTC()
	fromStatus := order.Status
	fromPayment := order.PaymentStatus
	changed := false
	histories := make([]domain.HistoryEntry, 0, 2)

	if in.Status != nil && *in.Status != order.Status {
		if *in.Status == domain.StatusCancelled {
			return domain.Order{}, apperrors.Conflict("Use the cancel endpoint to cancel an order")
		}
		if !order.Status.CanTransitionTo(*in.Status) {
			return domain.Order{}, apperrors.Conflict("Order status transition is not allowed")
		}
		to := *in.Status
		order.Status = to
		setStatusTime(&order, to, now)
		history, err := changeHistory(order.ID, "status_changed", &fromStatus, &to, nil, nil, "admin", in.ActorID, comment, now)
		if err != nil {
			return domain.Order{}, apperrors.Internal(err)
		}
		histories = append(histories, history)
		changed = true
	}

	if in.PaymentStatus != nil && *in.PaymentStatus != order.PaymentStatus {
		if !order.PaymentStatus.CanTransitionTo(*in.PaymentStatus) {
			return domain.Order{}, apperrors.Conflict("Payment status transition is not allowed")
		}
		if *in.PaymentStatus == domain.PaymentPaid && order.Status == domain.StatusCancelled {
			return domain.Order{}, apperrors.Conflict("Cancelled order cannot be paid")
		}
		to := *in.PaymentStatus
		order.PaymentStatus = to
		switch to {
		case domain.PaymentPaid:
			order.PaidAt = &now
		case domain.PaymentRefunded:
			order.RefundedAt = &now
		}
		if in.PaymentReference != nil {
			reference, err := domain.NormalizeText(*in.PaymentReference, 200, "payment_reference")
			if err != nil {
				return domain.Order{}, validationError(err)
			}
			if reference != "" {
				if to == domain.PaymentRefunded {
					order.RefundReference = &reference
				} else {
					order.PaymentReference = &reference
				}
			}
		}
		history, err := changeHistory(order.ID, "payment_changed", nil, nil, &fromPayment, &to, "admin", in.ActorID, comment, now)
		if err != nil {
			return domain.Order{}, apperrors.Internal(err)
		}
		histories = append(histories, history)
		changed = true
	}

	if !changed && comment == "" {
		return domain.Order{}, apperrors.Validation(apperrors.Detail{Field: "status", Code: "required"})
	}
	if !changed {
		history, err := changeHistory(order.ID, "note", nil, nil, nil, nil, "admin", in.ActorID, comment, now)
		if err != nil {
			return domain.Order{}, apperrors.Internal(err)
		}
		histories = append(histories, history)
	}

	order.UpdatedAt = now
	order.Version++
	if err := s.save(ctx, order, in.ExpectedVersion, histories...); err != nil {
		return domain.Order{}, err
	}
	if err := s.loadItems(ctx, &order); err != nil {
		return domain.Order{}, err
	}
	order.History = histories

	if order.Status != fromStatus {
		s.publish(ctx, statusChangedEvent(order, fromStatus, now, comment))
	}
	if order.PaymentStatus != fromPayment {
		s.publish(ctx, paymentChangedEvent(order, fromPayment, now))
	}
	return order, nil
}

func setStatusTime(order *domain.Order, status domain.Status, at time.Time) {
	switch status {
	case domain.StatusConfirmed:
		order.ConfirmedAt = &at
	case domain.StatusProcessing:
		order.ProcessingAt = &at
	case domain.StatusShipped:
		order.ShippedAt = &at
	case domain.StatusCompleted:
		order.CompletedAt = &at
	case domain.StatusCancelled:
		order.CancelledAt = &at
	}
}
