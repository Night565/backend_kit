package ports

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

var (
	ErrNotFound      = stderrors.New("not found")
	ErrConflict      = stderrors.New("conflict")
	ErrQuantityLimit = stderrors.New("quantity limit exceeded")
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

type CartRepository interface {
	Create(ctx context.Context, cart domain.Cart) (bool, error)
	LockUser(ctx context.Context, userID uuid.UUID) error
	GetByUserID(ctx context.Context, userID uuid.UUID, forUpdate bool) (domain.Cart, error)
	GetByGuestHash(ctx context.Context, hash []byte, forUpdate bool) (domain.Cart, error)
	Claim(ctx context.Context, cartID, userID uuid.UUID, at time.Time) error
	Update(ctx context.Context, cartID uuid.UUID, expiresAt *time.Time, at time.Time) error
	Delete(ctx context.Context, cartID uuid.UUID) error
	PurgeExpired(ctx context.Context, at time.Time, limit int) (int, error)
	PurgeEmpty(ctx context.Context, before time.Time, limit int) (int, error)
}

type ItemRepository interface {
	ListByCart(ctx context.Context, cartID uuid.UUID) ([]domain.Item, error)
	Add(ctx context.Context, item domain.Item, maxQuantity int) (domain.Item, error)
	UpsertCapped(ctx context.Context, item domain.Item, maxQuantity int) error
	SetQuantity(ctx context.Context, cartID, itemID uuid.UUID, quantity int, at time.Time) (bool, error)
	Delete(ctx context.Context, cartID, itemID uuid.UUID) (bool, error)
	DeleteAll(ctx context.Context, cartID uuid.UUID) (int64, error)
}

type Store interface {
	Carts() CartRepository
	Items() ItemRepository
	InTx(ctx context.Context, fn func(context.Context, Store) error) error
}
