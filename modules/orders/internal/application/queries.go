package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type ListInput struct {
	UserID        *uuid.UUID
	Admin         bool
	Status        *domain.Status
	PaymentStatus *domain.PaymentStatus
	Email         string
	Number        string
	From          *time.Time
	To            *time.Time
	Limit         int
	Cursor        string
}

type ListResult struct {
	Orders     []domain.Order
	NextCursor string
}

type GetInput struct {
	OrderID        uuid.UUID
	UserID         uuid.UUID
	Admin          bool
	IncludeHistory bool
}

type LookupInput struct {
	Number string
	Email  string
}

func (s *Service) List(ctx context.Context, in ListInput) (ListResult, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	filter := ports.OrderFilter{
		UserID:        in.UserID,
		Status:        in.Status,
		PaymentStatus: in.PaymentStatus,
		Limit:         limit + 1,
		From:          in.From,
		To:            in.To,
	}
	if !in.Admin {
		if in.UserID == nil || *in.UserID == uuid.Nil {
			return ListResult{}, apperrors.Unauthorized("Authentication required")
		}
	} else {
		if in.Number != "" {
			if err := domain.ValidateNumber(in.Number); err != nil {
				return ListResult{}, validationError(err)
			}
			filter.Number = strings.TrimSpace(in.Number)
		}
		if in.Email != "" {
			email := strings.ToLower(strings.TrimSpace(in.Email))
			if email == "" {
				return ListResult{}, apperrors.Validation(apperrors.Detail{Field: "email", Code: "required"})
			}
			filter.Email = email
		}
	}
	if in.From != nil && in.To != nil && in.From.After(*in.To) {
		return ListResult{}, apperrors.Validation(apperrors.Detail{Field: "to", Code: "range"})
	}
	if in.Cursor != "" {
		cursor, err := decodeCursor(in.Cursor)
		if err != nil {
			return ListResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	orders, err := s.store.Orders().List(ctx, filter)
	if err != nil {
		return ListResult{}, mapStoreError(err)
	}

	result := ListResult{Orders: orders}
	if len(orders) > limit {
		result.Orders = orders[:limit]
		last := result.Orders[len(result.Orders)-1]
		next, err := encodeCursor(ports.OrderCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		if err != nil {
			return ListResult{}, apperrors.Internal(err)
		}
		result.NextCursor = next
	}
	return result, nil
}

func (s *Service) Get(ctx context.Context, in GetInput) (domain.Order, error) {
	if in.OrderID == uuid.Nil {
		return domain.Order{}, apperrors.NotFound("Order not found")
	}
	order, err := s.store.Orders().GetByID(ctx, in.OrderID)
	if err != nil {
		return domain.Order{}, mapStoreError(err)
	}
	if !in.Admin {
		if order.UserID == nil || *order.UserID != in.UserID {
			return domain.Order{}, apperrors.NotFound("Order not found")
		}
	}
	if err := s.loadItems(ctx, &order); err != nil {
		return domain.Order{}, err
	}
	if in.IncludeHistory {
		history, err := s.store.History().ListByOrder(ctx, order.ID)
		if err != nil {
			return domain.Order{}, mapStoreError(err)
		}
		order.History = history
	}
	return order, nil
}

func (s *Service) Lookup(ctx context.Context, in LookupInput) (domain.Order, error) {
	number := strings.TrimSpace(in.Number)
	if err := domain.ValidateNumber(number); err != nil {
		return domain.Order{}, apperrors.NotFound("Order not found")
	}
	email, err := domain.NormalizeEmail(in.Email)
	if err != nil {
		return domain.Order{}, apperrors.NotFound("Order not found")
	}
	order, err := s.store.Orders().GetByNumberAndEmail(ctx, number, email)
	if err != nil {
		return domain.Order{}, mapStoreError(err)
	}
	if err := s.loadItems(ctx, &order); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

func (s *Service) loadItems(ctx context.Context, order *domain.Order) error {
	items, err := s.store.Items().ListByOrder(ctx, order.ID)
	if err != nil {
		return mapStoreError(err)
	}
	order.Items = items
	order.ItemCount = len(items)
	order.TotalQuantity = 0
	for _, item := range items {
		order.TotalQuantity += item.Quantity
	}
	return nil
}
