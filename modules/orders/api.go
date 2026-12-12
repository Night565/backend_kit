package orders

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/orders/internal/application"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

const (
	PermissionOrderRead   = domain.PermissionOrderRead
	PermissionOrderManage = domain.PermissionOrderManage
)

const (
	EventPlaced         = "orders.order.placed"
	EventStatusChanged  = "orders.order.status_changed"
	EventPaymentChanged = "orders.order.payment_changed"
)

type Variant struct {
	ID              uuid.UUID
	ProductID       uuid.UUID
	ProductSlug     string
	ProductTitle    string
	VariantTitle    string
	SKU             string
	PriceAmount     int64
	CompareAtAmount *int64
	Currency        string
	Available       bool
	CoverAssetID    *uuid.UUID
}

type CartIdentity struct {
	UserID     uuid.UUID
	GuestToken string
}

type CartLine struct {
	VariantID            uuid.UUID
	ProductID            uuid.UUID
	ProductSlug          string
	ProductTitle         string
	VariantTitle         string
	SKU                  string
	CoverAssetID         *uuid.UUID
	Quantity             int
	AddedUnitPriceAmount int64
}

type CartSnapshot struct {
	CartID          uuid.UUID
	UserID          *uuid.UUID
	Version         int64
	Currency        string
	Lines           []CartLine
	GuestToken      string
	ClearGuestToken bool
}

type CartCheckout struct {
	CartSnapshot
	Event events.Event
}

type PaymentStatus = domain.PaymentStatus

const (
	PaymentUnpaid   = domain.PaymentUnpaid
	PaymentPaid     = domain.PaymentPaid
	PaymentRefunded = domain.PaymentRefunded
)

type Order = domain.Order

type PaymentUpdateInput struct {
	OrderID   uuid.UUID
	Status    PaymentStatus
	Reference string
	Amount    int64
	At        time.Time
}

func (m *Module) UpdatePayment(ctx context.Context, in PaymentUpdateInput) (Order, error) {
	return m.service.UpdatePayment(ctx, application.PaymentUpdateInput{
		OrderID:   in.OrderID,
		Status:    in.Status,
		Reference: in.Reference,
		Amount:    in.Amount,
		At:        in.At,
	})
}
