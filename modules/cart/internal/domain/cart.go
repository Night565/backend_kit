package domain

import (
	"time"

	"github.com/google/uuid"
)

type Cart struct {
	ID             uuid.UUID
	UserID         *uuid.UUID
	GuestTokenHash []byte
	Currency       string
	Version        int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ExpiresAt      *time.Time
}

func (c Cart) IsGuest() bool {
	return c.UserID == nil
}

func (c Cart) Expired(at time.Time) bool {
	return c.ExpiresAt != nil && !c.ExpiresAt.After(at)
}

type Item struct {
	ID                   uuid.UUID
	CartID               uuid.UUID
	VariantID            uuid.UUID
	ProductID            uuid.UUID
	ProductSlug          string
	ProductTitle         string
	VariantTitle         string
	SKU                  string
	CoverAssetID         *uuid.UUID
	Quantity             int
	AddedUnitPriceAmount int64
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type Totals struct {
	ItemCount            int
	TotalQuantity        int
	UnavailableItemCount int
	SubtotalAmount       int64
}
