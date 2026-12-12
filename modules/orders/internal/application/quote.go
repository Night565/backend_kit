package application

import (
	"context"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type QuoteInput struct {
	Identity       ports.CartIdentity
	ShippingMethod domain.ShippingMethod
}

type QuoteLine struct {
	VariantID            uuid.UUID
	ProductID            uuid.UUID
	ProductSlug          string
	ProductTitle         string
	VariantTitle         string
	SKU                  string
	CoverAssetID         *uuid.UUID
	Quantity             int
	UnitPriceAmount      int64
	AddedUnitPriceAmount int64
	CompareAtAmount      *int64
	LineTotalAmount      int64
	Available            bool
	PriceChanged         bool
}

type Quote struct {
	CartID               uuid.UUID
	UserID               *uuid.UUID
	CartVersion          int64
	Currency             string
	ShippingMethod       domain.ShippingMethod
	Items                []QuoteLine
	ItemCount            int
	TotalQuantity        int
	UnavailableItemCount int
	SubtotalAmount       int64
	DeliveryAmount       int64
	TotalAmount          int64
}

func (s *Service) Quote(ctx context.Context, in QuoteInput) (Quote, error) {
	if !in.ShippingMethod.Valid() {
		return Quote{}, apperrors.Validation(apperrors.Detail{Field: "shipping.method", Code: "oneof"})
	}

	snapshot, err := s.cart.CheckoutSnapshot(ctx, in.Identity)
	if err != nil {
		return Quote{}, mapStoreError(err)
	}
	if snapshot.CartID == uuid.Nil || len(snapshot.Lines) == 0 {
		return Quote{}, apperrors.Validation(apperrors.Detail{Field: "items", Code: "empty"})
	}
	if snapshot.Currency != s.currency {
		return Quote{}, apperrors.Conflict("Cart currency is not supported")
	}

	variants, err := s.variants(ctx, snapshot.Lines)
	if err != nil {
		return Quote{}, err
	}

	quote := Quote{
		CartID:         snapshot.CartID,
		UserID:         snapshot.UserID,
		CartVersion:    snapshot.Version,
		Currency:       snapshot.Currency,
		ShippingMethod: in.ShippingMethod,
		Items:          make([]QuoteLine, 0, len(snapshot.Lines)),
	}
	for _, cartLine := range snapshot.Lines {
		variant, found := variants[cartLine.VariantID]
		line := QuoteLine{
			VariantID:            cartLine.VariantID,
			ProductID:            cartLine.ProductID,
			ProductSlug:          cartLine.ProductSlug,
			ProductTitle:         cartLine.ProductTitle,
			VariantTitle:         cartLine.VariantTitle,
			SKU:                  cartLine.SKU,
			CoverAssetID:         cartLine.CoverAssetID,
			Quantity:             cartLine.Quantity,
			UnitPriceAmount:      cartLine.AddedUnitPriceAmount,
			AddedUnitPriceAmount: cartLine.AddedUnitPriceAmount,
		}
		if found {
			line.ProductID = variant.ProductID
			line.ProductSlug = variant.ProductSlug
			line.ProductTitle = variant.ProductTitle
			line.VariantTitle = variant.VariantTitle
			line.SKU = variant.SKU
			line.CoverAssetID = variant.CoverAssetID
			line.UnitPriceAmount = variant.PriceAmount
			line.CompareAtAmount = variant.CompareAtAmount
			line.Available = variant.Available && variant.Currency == snapshot.Currency
			line.PriceChanged = line.Available && variant.PriceAmount != cartLine.AddedUnitPriceAmount
		}
		line.LineTotalAmount = line.UnitPriceAmount * int64(line.Quantity)
		quote.Items = append(quote.Items, line)
		quote.ItemCount++
		quote.TotalQuantity += line.Quantity
		if line.Available {
			quote.SubtotalAmount += line.LineTotalAmount
		} else {
			quote.UnavailableItemCount++
		}
	}

	quote.DeliveryAmount = s.deliveryFor(in.ShippingMethod)
	quote.TotalAmount = quote.SubtotalAmount + quote.DeliveryAmount
	return quote, nil
}

func (s *Service) variants(ctx context.Context, lines []ports.CartLine) (map[uuid.UUID]ports.Variant, error) {
	if len(lines) == 0 {
		return map[uuid.UUID]ports.Variant{}, nil
	}
	if len(lines) > s.maxItems {
		return nil, apperrors.Validation(apperrors.Detail{Field: "items", Code: "max"})
	}
	ids := make([]uuid.UUID, 0, len(lines))
	for _, line := range lines {
		ids = append(ids, line.VariantID)
	}
	variants, err := s.catalog.Variants(ctx, ids)
	if err != nil {
		s.logger(ctx).Error("orders catalog lookup failed", "error", err)
		return nil, apperrors.Unavailable("Catalog is temporarily unavailable").WithCause(err)
	}
	result := make(map[uuid.UUID]ports.Variant, len(variants))
	for _, variant := range variants {
		result[variant.ID] = variant
	}
	return result, nil
}

func (s *Service) deliveryFor(method domain.ShippingMethod) int64 {
	if method == domain.ShippingDelivery {
		return s.deliveryAmount
	}
	return 0
}
