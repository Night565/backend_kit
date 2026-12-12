package application

import (
	"context"
	"time"

	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

func (s *Service) Get(ctx context.Context, identity Identity) (Session, error) {
	now := s.clock.Now().UTC()

	var session Session
	var resultCart *domain.Cart
	var items []domain.Item
	var merged bool
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		resolved, err := s.resolve(ctx, store, identity, now, false)
		if err != nil {
			return err
		}

		session = Session{
			GuestToken:      resolved.guestToken,
			ClearGuestToken: resolved.clearGuest,
		}
		if resolved.cart == nil {
			return nil
		}

		resultCart = resolved.cart
		items, err = store.Items().ListByCart(ctx, resolved.cart.ID)
		if err != nil {
			return err
		}
		merged = resolved.merged
		return nil
	})
	if err != nil {
		return Session{}, mapStoreError(err)
	}

	view, err := s.buildView(ctx, resultCart, items)
	if err != nil {
		return Session{}, err
	}
	session.Cart = view

	if merged {
		s.publishUpdated(ctx, session.Cart)
	}
	return session, nil
}

func (s *Service) Clear(ctx context.Context, identity Identity) (Session, error) {
	now := s.clock.Now().UTC()

	var session Session
	var changed bool
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		resolved, err := s.resolve(ctx, store, identity, now, false)
		if err != nil {
			return err
		}
		if resolved.cart == nil {
			session = Session{
				Cart:            emptyView(s.currency),
				GuestToken:      resolved.guestToken,
				ClearGuestToken: resolved.clearGuest,
			}
			return nil
		}

		if _, err := store.Items().DeleteAll(ctx, resolved.cart.ID); err != nil {
			return err
		}
		if err := s.bump(ctx, store, resolved.cart, now); err != nil {
			return err
		}

		cartID := resolved.cart.ID
		session = Session{
			Cart: View{
				ID:        &cartID,
				UserID:    resolved.cart.UserID,
				Currency:  resolved.cart.Currency,
				Version:   resolved.cart.Version,
				Items:     []Line{},
				UpdatedAt: &resolved.cart.UpdatedAt,
				ExpiresAt: resolved.cart.ExpiresAt,
			},
			GuestToken:      resolved.guestToken,
			ClearGuestToken: resolved.clearGuest,
		}
		changed = true
		return nil
	})
	if err != nil {
		return Session{}, mapStoreError(err)
	}

	if changed {
		s.publishUpdated(ctx, session.Cart)
	}
	return session, nil
}

func (s *Service) bump(ctx context.Context, store ports.Store, cart *domain.Cart, now time.Time) error {
	var expiresAt *time.Time
	if cart.IsGuest() {
		expiry := now.Add(s.guestRetention)
		expiresAt = &expiry
		cart.ExpiresAt = expiresAt
	}
	if err := store.Carts().Update(ctx, cart.ID, expiresAt, now); err != nil {
		return err
	}
	cart.Version++
	cart.UpdatedAt = now
	return nil
}
