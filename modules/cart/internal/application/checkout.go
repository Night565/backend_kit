package application

import (
	"context"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
)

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
	Event ports.UpdatedEvent
}

func (s *Service) CheckoutSnapshot(ctx context.Context, identity Identity) (CheckoutSnapshot, error) {
	now := s.clock.Now().UTC()

	var snapshot CheckoutSnapshot
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		resolved, err := s.resolve(ctx, store, identity, now, false)
		if err != nil {
			return err
		}

		snapshot = CheckoutSnapshot{
			Currency:        s.currency,
			GuestToken:      resolved.guestToken,
			ClearGuestToken: resolved.clearGuest,
		}
		if resolved.cart == nil {
			return nil
		}

		items, err := store.Items().ListByCart(ctx, resolved.cart.ID)
		if err != nil {
			return err
		}

		snapshot.CartID = resolved.cart.ID
		snapshot.UserID = resolved.cart.UserID
		snapshot.Version = resolved.cart.Version
		snapshot.Currency = resolved.cart.Currency
		snapshot.Lines = make([]CheckoutLine, 0, len(items))
		for _, item := range items {
			snapshot.Lines = append(snapshot.Lines, CheckoutLine{
				VariantID:            item.VariantID,
				ProductID:            item.ProductID,
				ProductSlug:          item.ProductSlug,
				ProductTitle:         item.ProductTitle,
				VariantTitle:         item.VariantTitle,
				SKU:                  item.SKU,
				CoverAssetID:         item.CoverAssetID,
				Quantity:             item.Quantity,
				AddedUnitPriceAmount: item.AddedUnitPriceAmount,
			})
		}
		return nil
	})
	if err != nil {
		return CheckoutSnapshot{}, mapStoreError(err)
	}
	return snapshot, nil
}

func (s *Service) Checkout(ctx context.Context, store ports.Store, identity Identity, expectedVersion int64) (CheckoutResult, error) {
	if expectedVersion <= 0 {
		return CheckoutResult{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	now := s.clock.Now().UTC()
	resolved, err := s.resolve(ctx, store, identity, now, false)
	if err != nil {
		return CheckoutResult{}, mapStoreError(err)
	}
	if resolved.cart == nil {
		return CheckoutResult{}, apperrors.Validation(apperrors.Detail{Field: "items", Code: "empty"})
	}
	if resolved.cart.Version != expectedVersion {
		return CheckoutResult{}, apperrors.PreconditionFailed("Cart was changed by another request")
	}

	items, err := store.Items().ListByCart(ctx, resolved.cart.ID)
	if err != nil {
		return CheckoutResult{}, mapStoreError(err)
	}
	if len(items) == 0 {
		return CheckoutResult{}, apperrors.Validation(apperrors.Detail{Field: "items", Code: "empty"})
	}

	lines := make([]CheckoutLine, 0, len(items))
	for _, item := range items {
		lines = append(lines, CheckoutLine{
			VariantID:            item.VariantID,
			ProductID:            item.ProductID,
			ProductSlug:          item.ProductSlug,
			ProductTitle:         item.ProductTitle,
			VariantTitle:         item.VariantTitle,
			SKU:                  item.SKU,
			CoverAssetID:         item.CoverAssetID,
			Quantity:             item.Quantity,
			AddedUnitPriceAmount: item.AddedUnitPriceAmount,
		})
	}

	if _, err := store.Items().DeleteAll(ctx, resolved.cart.ID); err != nil {
		return CheckoutResult{}, mapStoreError(err)
	}
	if err := s.bump(ctx, store, resolved.cart, now); err != nil {
		return CheckoutResult{}, mapStoreError(err)
	}

	return CheckoutResult{
		CheckoutSnapshot: CheckoutSnapshot{
			CartID:          resolved.cart.ID,
			UserID:          resolved.cart.UserID,
			Version:         resolved.cart.Version,
			Currency:        resolved.cart.Currency,
			Lines:           lines,
			GuestToken:      resolved.guestToken,
			ClearGuestToken: resolved.clearGuest,
		},
		Event: ports.UpdatedEvent{
			CartID:         resolved.cart.ID,
			UserID:         resolved.cart.UserID,
			ItemCount:      0,
			TotalQuantity:  0,
			SubtotalAmount: 0,
			Currency:       resolved.cart.Currency,
			At:             now,
		},
	}, nil
}
