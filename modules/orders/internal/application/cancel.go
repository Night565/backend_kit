package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type CancelInput struct {
	OrderID         uuid.UUID
	UserID          uuid.UUID
	Admin           bool
	ExpectedVersion int64
	Reason          string
}

func (s *Service) Cancel(ctx context.Context, in CancelInput) (domain.Order, error) {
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
	if !in.Admin {
		if order.UserID == nil || *order.UserID != in.UserID {
			return domain.Order{}, apperrors.NotFound("Order not found")
		}
		if !order.Status.CustomerCancelable() || order.PaymentStatus != domain.PaymentUnpaid {
			return domain.Order{}, apperrors.Conflict("Order cannot be cancelled")
		}
	} else if !order.Status.AdminCancelable() {
		return domain.Order{}, apperrors.Conflict("Order cannot be cancelled")
	}

	reason, err := domain.NormalizeText(in.Reason, domain.MaxCommentLength, "reason")
	if err != nil {
		return domain.Order{}, validationError(err)
	}

	now := s.clock.Now().UTC()
	from := order.Status
	order.Status = domain.StatusCancelled
	order.CancelledAt = &now
	order.CancelReason = reason
	order.UpdatedAt = now
	order.Version++

	actorType := "customer"
	actorID := in.UserID
	if in.Admin {
		actorType = "admin"
	}
	history, err := changeHistory(order.ID, "status_changed", &from, &order.Status, nil, nil, actorType, actorID, reason, now)
	if err != nil {
		return domain.Order{}, apperrors.Internal(err)
	}

	if err := s.save(ctx, order, in.ExpectedVersion, history); err != nil {
		return domain.Order{}, err
	}
	if err := s.loadItems(ctx, &order); err != nil {
		return domain.Order{}, err
	}
	order.History = []domain.HistoryEntry{history}
	s.publish(ctx, statusChangedEvent(order, from, now, reason))
	return order, nil
}

func (s *Service) save(ctx context.Context, order domain.Order, expectedVersion int64, history ...domain.HistoryEntry) error {
	return s.store.InTx(ctx, func(ctx context.Context, _ database.DBTX, store ports.Store) error {
		updated, err := store.Orders().Save(ctx, order, expectedVersion)
		if err != nil {
			return err
		}
		if !updated {
			return apperrors.PreconditionFailed("Order was changed by another request")
		}
		for _, entry := range history {
			if err := store.History().Create(ctx, entry); err != nil {
				return err
			}
		}
		return nil
	})
}

func changeHistory(
	orderID uuid.UUID,
	eventType string,
	fromStatus, toStatus *domain.Status,
	fromPayment, toPayment *domain.PaymentStatus,
	actorType string,
	actorID uuid.UUID,
	comment string,
	at time.Time,
) (domain.HistoryEntry, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return domain.HistoryEntry{}, err
	}
	var actor *uuid.UUID
	if actorID != uuid.Nil {
		value := actorID
		actor = &value
	}
	return domain.HistoryEntry{
		ID:                id,
		OrderID:           orderID,
		EventType:         eventType,
		FromStatus:        fromStatus,
		ToStatus:          toStatus,
		FromPaymentStatus: fromPayment,
		ToPaymentStatus:   toPayment,
		ActorType:         actorType,
		ActorID:           actor,
		Comment:           comment,
		CreatedAt:         at,
	}, nil
}
