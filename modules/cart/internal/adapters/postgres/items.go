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

const itemColumns = `id, cart_id, variant_id, product_id, product_slug, product_title, variant_title, sku, cover_asset_id, quantity, added_unit_price_amount, created_at, updated_at`

type itemRepository struct {
	db database.DBTX
}

func (r *itemRepository) ListByCart(ctx context.Context, cartID uuid.UUID) ([]domain.Item, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+itemColumns+`
		FROM cart_items
		WHERE cart_id = $1
		ORDER BY created_at, id`, cartID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list cart items: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Item, 0)
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate cart items: %w", err)
	}
	return items, nil
}

func (r *itemRepository) Add(ctx context.Context, item domain.Item, maxQuantity int) (domain.Item, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO cart_items (
			id, cart_id, variant_id, product_id, product_slug, product_title,
			variant_title, sku, cover_asset_id, quantity, added_unit_price_amount,
			created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (cart_id, variant_id) DO UPDATE
		SET quantity = cart_items.quantity + EXCLUDED.quantity,
			updated_at = EXCLUDED.updated_at
		WHERE cart_items.quantity + EXCLUDED.quantity <= $14
		RETURNING `+itemColumns,
		item.ID,
		item.CartID,
		item.VariantID,
		item.ProductID,
		item.ProductSlug,
		item.ProductTitle,
		item.VariantTitle,
		item.SKU,
		item.CoverAssetID,
		item.Quantity,
		item.AddedUnitPriceAmount,
		item.CreatedAt,
		item.UpdatedAt,
		maxQuantity,
	)
	added, err := scanItem(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Item{}, ports.ErrQuantityLimit
		}
		return domain.Item{}, fmt.Errorf("postgres: add cart item: %w", err)
	}
	return added, nil
}

func (r *itemRepository) UpsertCapped(ctx context.Context, item domain.Item, maxQuantity int) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO cart_items (
			id, cart_id, variant_id, product_id, product_slug, product_title,
			variant_title, sku, cover_asset_id, quantity, added_unit_price_amount,
			created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (cart_id, variant_id) DO UPDATE
		SET quantity = LEAST(cart_items.quantity + EXCLUDED.quantity, $14),
			updated_at = EXCLUDED.updated_at`,
		item.ID,
		item.CartID,
		item.VariantID,
		item.ProductID,
		item.ProductSlug,
		item.ProductTitle,
		item.VariantTitle,
		item.SKU,
		item.CoverAssetID,
		item.Quantity,
		item.AddedUnitPriceAmount,
		item.CreatedAt,
		item.UpdatedAt,
		maxQuantity,
	)
	if err != nil {
		return fmt.Errorf("postgres: merge cart item: %w", err)
	}
	return nil
}

func (r *itemRepository) SetQuantity(ctx context.Context, cartID, itemID uuid.UUID, quantity int, at time.Time) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE cart_items
		SET quantity = $3, updated_at = $4
		WHERE id = $1 AND cart_id = $2`,
		itemID, cartID, quantity, at,
	)
	if err != nil {
		return false, fmt.Errorf("postgres: update cart item: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *itemRepository) Delete(ctx context.Context, cartID, itemID uuid.UUID) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM cart_items
		WHERE id = $1 AND cart_id = $2`,
		itemID, cartID,
	)
	if err != nil {
		return false, fmt.Errorf("postgres: delete cart item: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *itemRepository) DeleteAll(ctx context.Context, cartID uuid.UUID) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM cart_items WHERE cart_id = $1`, cartID)
	if err != nil {
		return 0, fmt.Errorf("postgres: clear cart items: %w", err)
	}
	return tag.RowsAffected(), nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanItem(row rowScanner) (domain.Item, error) {
	var item domain.Item
	if err := row.Scan(
		&item.ID,
		&item.CartID,
		&item.VariantID,
		&item.ProductID,
		&item.ProductSlug,
		&item.ProductTitle,
		&item.VariantTitle,
		&item.SKU,
		&item.CoverAssetID,
		&item.Quantity,
		&item.AddedUnitPriceAmount,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return domain.Item{}, err
	}
	return item, nil
}

var _ ports.ItemRepository = (*itemRepository)(nil)
