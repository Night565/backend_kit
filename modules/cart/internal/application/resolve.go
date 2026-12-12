package application

import (
	"context"
	stderrors "errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

type Identity struct {
	UserID     uuid.UUID
	GuestToken string
}

type Session struct {
	Cart            View
	GuestToken      string
	ClearGuestToken bool
}

type resolveResult struct {
	cart       *domain.Cart
	guestToken string
	clearGuest bool
	merged     bool
}

func (s *Service) resolve(ctx context.Context, store ports.Store, identity Identity, now time.Time, create bool) (resolveResult, error) {
	var result resolveResult

	guestToken := identity.GuestToken
	if guestToken != "" && !validGuestToken(guestToken) {
		guestToken = ""
		result.clearGuest = true
	}

	var userCart *domain.Cart
	if identity.UserID != uuid.Nil {
		if err := store.Carts().LockUser(ctx, identity.UserID); err != nil {
			return resolveResult{}, err
		}
		cart, err := store.Carts().GetByUserID(ctx, identity.UserID, true)
		if err != nil && !stderrors.Is(err, ports.ErrNotFound) {
			return resolveResult{}, err
		}
		if err == nil {
			userCart = &cart
		}
	}

	var guestCart *domain.Cart
	if guestToken != "" {
		cart, err := store.Carts().GetByGuestHash(ctx, hashGuestToken(guestToken), true)
		if err != nil && !stderrors.Is(err, ports.ErrNotFound) {
			return resolveResult{}, err
		}
		if err == nil {
			if cart.Expired(now) {
				if err := store.Carts().Delete(ctx, cart.ID); err != nil {
					return resolveResult{}, err
				}
				result.clearGuest = true
			} else {
				guestCart = &cart
			}
		} else {
			result.clearGuest = true
		}
	}

	if identity.UserID != uuid.Nil && guestCart != nil {
		if userCart == nil {
			if err := store.Carts().Claim(ctx, guestCart.ID, identity.UserID, now); err != nil {
				return resolveResult{}, err
			}
			claimed := *guestCart
			userID := identity.UserID
			claimed.UserID = &userID
			claimed.GuestTokenHash = nil
			claimed.ExpiresAt = nil
			claimed.Version++
			claimed.UpdatedAt = now
			userCart = &claimed
			result.merged = true
		} else if userCart.ID != guestCart.ID {
			if err := s.mergeItems(ctx, store, guestCart.ID, userCart.ID, now); err != nil {
				return resolveResult{}, err
			}
			if err := store.Carts().Delete(ctx, guestCart.ID); err != nil {
				return resolveResult{}, err
			}
			if err := store.Carts().Update(ctx, userCart.ID, nil, now); err != nil {
				return resolveResult{}, err
			}
			userCart.Version++
			userCart.UpdatedAt = now
			result.merged = true
		}
		guestCart = nil
		result.clearGuest = true
	}

	switch {
	case userCart != nil:
		result.cart = userCart
	case guestCart != nil:
		result.cart = guestCart
		result.guestToken = guestToken
	case !create:
		return result, nil
	case identity.UserID != uuid.Nil:
		cart, err := s.createUserCart(ctx, store, identity.UserID, now)
		if err != nil {
			return resolveResult{}, err
		}
		result.cart = cart
	default:
		cart, token, err := s.createGuestCart(ctx, store, now)
		if err != nil {
			return resolveResult{}, err
		}
		result.cart = cart
		result.guestToken = token
	}

	return result, nil
}

func (s *Service) mergeItems(ctx context.Context, store ports.Store, fromCartID, toCartID uuid.UUID, now time.Time) error {
	items, err := store.Items().ListByCart(ctx, fromCartID)
	if err != nil {
		return err
	}
	for _, item := range items {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		item.ID = id
		item.CartID = toCartID
		item.UpdatedAt = now
		if err := store.Items().UpsertCapped(ctx, item, s.limits.MaxQuantityPerLine); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) createUserCart(ctx context.Context, store ports.Store, userID uuid.UUID, now time.Time) (*domain.Cart, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	cart := domain.Cart{
		ID:        id,
		UserID:    &userID,
		Currency:  s.currency,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	created, err := store.Carts().Create(ctx, cart)
	if err != nil {
		return nil, err
	}
	if created {
		return &cart, nil
	}
	existing, err := store.Carts().GetByUserID(ctx, userID, true)
	if err != nil {
		return nil, err
	}
	return &existing, nil
}

func (s *Service) createGuestCart(ctx context.Context, store ports.Store, now time.Time) (*domain.Cart, string, error) {
	for attempt := 0; attempt < 2; attempt++ {
		token, err := newGuestToken()
		if err != nil {
			return nil, "", err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, "", err
		}
		expiresAt := now.Add(s.guestRetention)
		cart := domain.Cart{
			ID:             id,
			GuestTokenHash: hashGuestToken(token),
			Currency:       s.currency,
			Version:        1,
			CreatedAt:      now,
			UpdatedAt:      now,
			ExpiresAt:      &expiresAt,
		}
		created, err := store.Carts().Create(ctx, cart)
		if err != nil {
			return nil, "", err
		}
		if created {
			return &cart, token, nil
		}
	}
	return nil, "", fmt.Errorf("cart: failed to allocate a unique guest token")
}
