package ports

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

var (
	ErrNotFound       = stderrors.New("not found")
	ErrConflict       = stderrors.New("conflict")
	ErrNumberConflict = stderrors.New("number conflict")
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

type Catalog interface {
	Variants(ctx context.Context, ids []uuid.UUID) ([]Variant, error)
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

type Cart interface {
	CheckoutSnapshot(ctx context.Context, identity CartIdentity) (CartSnapshot, error)
	Checkout(ctx context.Context, tx database.DBTX, identity CartIdentity, expectedVersion int64) (CartCheckout, error)
}

type OrderFilter struct {
	UserID        *uuid.UUID
	Status        *domain.Status
	PaymentStatus *domain.PaymentStatus
	Email         string
	Number        string
	From          *time.Time
	To            *time.Time
	Limit         int
	Cursor        OrderCursor
}

type OrderCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type OrderRepository interface {
	Create(ctx context.Context, order domain.Order) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Order, error)
	GetByNumberAndEmail(ctx context.Context, number, email string) (domain.Order, error)
	List(ctx context.Context, filter OrderFilter) ([]domain.Order, error)
	Save(ctx context.Context, order domain.Order, expectedVersion int64) (bool, error)
}

type ItemRepository interface {
	CreateMany(ctx context.Context, items []domain.Item) error
	ListByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.Item, error)
}

type HistoryRepository interface {
	Create(ctx context.Context, entry domain.HistoryEntry) error
	ListByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.HistoryEntry, error)
}

type Store interface {
	Orders() OrderRepository
	Items() ItemRepository
	History() HistoryRepository
	InTx(ctx context.Context, fn func(context.Context, database.DBTX, Store) error) error
}

type EventPublisher interface {
	Publish(ctx context.Context, event events.Event) error
}
