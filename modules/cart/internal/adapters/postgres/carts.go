package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

const cartColumns = `id, user_id, guest_token_hash, currency, version, created_at, updated_at, expires_at`

type cartRepository struct {
	db database.DBTX
}

func (r *cartRepository) Create(ctx context.Context, cart domain.Cart) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO cart_carts (
			id, user_id, guest_token_hash, currency, version, created_at, updated_at, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT DO NOTHING`,
		cart.ID,
		cart.UserID,
		cart.GuestTokenHash,
		cart.Currency,
		cart.Version,
		cart.CreatedAt,
		cart.UpdatedAt,
		cart.ExpiresAt,
	)
	if err != nil {
		return false, fmt.Errorf("postgres: create cart: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *cartRepository) LockUser(ctx context.Context, userID uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1::text)::bigint)`, userID.String()); err != nil {
		return fmt.Errorf("postgres: lock cart user: %w", err)
	}
	return nil
}

func (r *cartRepository) GetByUserID(ctx context.Context, userID uuid.UUID, forUpdate bool) (domain.Cart, error) {
	query := `SELECT ` + cartColumns + ` FROM cart_carts WHERE user_id = $1`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	return r.get(ctx, query, userID)
}

func (r *cartRepository) GetByGuestHash(ctx context.Context, hash []byte, forUpdate bool) (domain.Cart, error) {
	query := `SELECT ` + cartColumns + ` FROM cart_carts WHERE guest_token_hash = $1`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	return r.get(ctx, query, hash)
}

func (r *cartRepository) get(ctx context.Context, query string, arg any) (domain.Cart, error) {
	var cart domain.Cart
	err := r.db.QueryRow(ctx, query, arg).Scan(
		&cart.ID,
		&cart.UserID,
		&cart.GuestTokenHash,
		&cart.Currency,
		&cart.Version,
		&cart.CreatedAt,
		&cart.UpdatedAt,
		&cart.ExpiresAt,
	)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Cart{}, ports.ErrNotFound
		}
		return domain.Cart{}, fmt.Errorf("postgres: get cart: %w", err)
	}
	return cart, nil
}

func (r *cartRepository) Claim(ctx context.Context, cartID, userID uuid.UUID, at time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE cart_carts
		SET user_id = $2, guest_token_hash = NULL, expires_at = NULL,
			version = version + 1, updated_at = $3
		WHERE id = $1 AND user_id IS NULL AND guest_token_hash IS NOT NULL`,
		cartID, userID, at,
	)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return ports.ErrConflict
		}
		return fmt.Errorf("postgres: claim cart: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *cartRepository) Update(ctx context.Context, cartID uuid.UUID, expiresAt *time.Time, at time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE cart_carts
		SET version = version + 1, updated_at = $3, expires_at = $2
		WHERE id = $1`,
		cartID, expiresAt, at,
	)
	if err != nil {
		return fmt.Errorf("postgres: update cart: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *cartRepository) Delete(ctx context.Context, cartID uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM cart_carts WHERE id = $1`, cartID); err != nil {
		return fmt.Errorf("postgres: delete cart: %w", err)
	}
	return nil
}

func (r *cartRepository) PurgeExpired(ctx context.Context, at time.Time, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM cart_carts
		WHERE id IN (
			SELECT id
			FROM cart_carts
			WHERE expires_at IS NOT NULL AND expires_at <= $1
			ORDER BY expires_at
			LIMIT $2
		)`, at, limit)
	if err != nil {
		return 0, fmt.Errorf("postgres: purge expired carts: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *cartRepository) PurgeEmpty(ctx context.Context, before time.Time, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM cart_carts
		WHERE id IN (
			SELECT c.id
			FROM cart_carts c
			WHERE c.updated_at <= $1
				AND NOT EXISTS (
					SELECT 1 FROM cart_items i WHERE i.cart_id = c.id
				)
			ORDER BY c.updated_at
			LIMIT $2
		)`, before, limit)
	if err != nil {
		return 0, fmt.Errorf("postgres: purge empty carts: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

var _ ports.CartRepository = (*cartRepository)(nil)
