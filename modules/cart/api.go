package cart

import (
	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
)

const EventUpdated = ports.EventUpdated

type UpdatedEvent = ports.UpdatedEvent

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

type CheckoutIdentity struct {
	UserID     uuid.UUID
	GuestToken string
}

type CheckoutLine struct {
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

type CheckoutSnapshot struct {
	CartID          uuid.UUID
	UserID          *uuid.UUID
	Version         int64
	Currency        string
	Lines           []CheckoutLine
	GuestToken      string
	ClearGuestToken bool
}

type CheckoutResult struct {
	CheckoutSnapshot
	Event UpdatedEvent
}
