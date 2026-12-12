package application

import (
	"context"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

type AddInput struct {
	Identity
	VariantID uuid.UUID
	Quantity  int
}

type UpdateInput struct {
	Identity
	ItemID          uuid.UUID
	Quantity        int
	ExpectedVersion int64
}

type RemoveInput struct {
	Identity
	ItemID uuid.UUID
}

func (s *Service) Add(ctx context.Context, in AddInput) (Session, error) {
	if in.VariantID == uuid.Nil {
		return Session{}, apperrors.Validation(apperrors.Detail{Field: "variant_id", Code: "required"})
	}
	if err := s.limits.ValidateQuantity(in.Quantity); err != nil {
		return Session{}, validationError(err)
	}

	variants, err := s.variants(ctx, []uuid.UUID{in.VariantID})
	if err != nil {
		return Session{}, err
	}
	variant, ok := variants[in.VariantID]
	if !ok {
		return Session{}, apperrors.NotFound("Variant not found")
	}
	if !variant.Available {
		return Session{}, apperrors.Conflict("Variant is not available").
			WithDetails(apperrors.Detail{Field: "variant_id", Code: "unavailable"})
	}
	if variant.Currency != s.currency {
		return Session{}, apperrors.Conflict("Variant currency is not supported")
	}

	now := s.clock.Now().UTC()
	var guestToken string
	var clearGuest bool
	var resultCart *domain.Cart
	var cartItems []domain.Item
	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		resolved, err := s.resolve(ctx, store, in.Identity, now, true)
		if err != nil {
			return err
		}
		if resolved.cart.Currency != variant.Currency {
			return apperrors.Conflict("Cart currency does not match variant currency")
		}
		guestToken = resolved.guestToken
		clearGuest = resolved.clearGuest

		items, err := store.Items().ListByCart(ctx, resolved.cart.ID)
		if err != nil {
			return err
		}
		exists := false
		for _, item := range items {
			if item.VariantID == variant.ID {
				exists = true
				break
			}
		}
		if !exists && len(items) >= s.limits.MaxItems {
			return apperrors.Validation(apperrors.Detail{Field: "items", Code: "max"})
		}

		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err := store.Items().Add(ctx, domain.Item{
			ID:                   id,
			CartID:               resolved.cart.ID,
			VariantID:            variant.ID,
			ProductID:            variant.ProductID,
			ProductSlug:          variant.ProductSlug,
			ProductTitle:         variant.ProductTitle,
			VariantTitle:         variant.VariantTitle,
			SKU:                  variant.SKU,
			CoverAssetID:         variant.CoverAssetID,
			Quantity:             in.Quantity,
			AddedUnitPriceAmount: variant.PriceAmount,
			CreatedAt:            now,
			UpdatedAt:            now,
		}, s.limits.MaxQuantityPerLine); err != nil {
			return err
		}
		if err := s.bump(ctx, store, resolved.cart, now); err != nil {
			return err
		}

		cartItems, err = store.Items().ListByCart(ctx, resolved.cart.ID)
		if err != nil {
			return err
		}
		resultCart = resolved.cart
		return nil
	})
	if err != nil {
		return Session{}, mapStoreError(err)
	}

	view := s.mutationView(ctx, resultCart, cartItems)
	session := Session{
		Cart:            view,
		GuestToken:      guestToken,
		ClearGuestToken: clearGuest,
	}
	s.publishUpdated(ctx, session.Cart)
	return session, nil
}

func (s *Service) Update(ctx context.Context, in UpdateInput) (Session, error) {
	if in.ItemID == uuid.Nil {
		return Session{}, apperrors.NotFound("Cart item not found")
	}
	if err := s.limits.ValidateQuantity(in.Quantity); err != nil {
		return Session{}, validationError(err)
	}
	if in.ExpectedVersion <= 0 {
		return Session{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	now := s.clock.Now().UTC()
	var guestToken string
	var clearGuest bool
	var resultCart *domain.Cart
	var cartItems []domain.Item
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		resolved, err := s.resolve(ctx, store, in.Identity, now, false)
		if err != nil {
			return err
		}
		if resolved.cart == nil {
			return apperrors.NotFound("Cart item not found")
		}
		if resolved.cart.Version != in.ExpectedVersion {
			return apperrors.PreconditionFailed("Cart was changed by another request")
		}
		found, err := store.Items().SetQuantity(ctx, resolved.cart.ID, in.ItemID, in.Quantity, now)
		if err != nil {
			return err
		}
		if !found {
			return apperrors.NotFound("Cart item not found")
		}
		if err := s.bump(ctx, store, resolved.cart, now); err != nil {
			return err
		}

		cartItems, err = store.Items().ListByCart(ctx, resolved.cart.ID)
		if err != nil {
			return err
		}
		resultCart = resolved.cart
		guestToken = resolved.guestToken
		clearGuest = resolved.clearGuest
		return nil
	})
	if err != nil {
		return Session{}, mapStoreError(err)
	}

	view := s.mutationView(ctx, resultCart, cartItems)
	session := Session{
		Cart:            view,
		GuestToken:      guestToken,
		ClearGuestToken: clearGuest,
	}
	s.publishUpdated(ctx, session.Cart)
	return session, nil
}

func (s *Service) Remove(ctx context.Context, in RemoveInput) (Session, error) {
	if in.ItemID == uuid.Nil {
		return Session{}, apperrors.NotFound("Cart item not found")
	}

	now := s.clock.Now().UTC()
	var guestToken string
	var clearGuest bool
	var resultCart *domain.Cart
	var cartItems []domain.Item
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		resolved, err := s.resolve(ctx, store, in.Identity, now, false)
		if err != nil {
			return err
		}
		if resolved.cart == nil {
			return apperrors.NotFound("Cart item not found")
		}
		found, err := store.Items().Delete(ctx, resolved.cart.ID, in.ItemID)
		if err != nil {
			return err
		}
		if !found {
			return apperrors.NotFound("Cart item not found")
		}
		if err := s.bump(ctx, store, resolved.cart, now); err != nil {
			return err
		}

		cartItems, err = store.Items().ListByCart(ctx, resolved.cart.ID)
		if err != nil {
			return err
		}
		resultCart = resolved.cart
		guestToken = resolved.guestToken
		clearGuest = resolved.clearGuest
		return nil
	})
	if err != nil {
		return Session{}, mapStoreError(err)
	}

	view := s.mutationView(ctx, resultCart, cartItems)
	session := Session{
		Cart:            view,
		GuestToken:      guestToken,
		ClearGuestToken: clearGuest,
	}
	s.publishUpdated(ctx, session.Cart)
	return session, nil
}
