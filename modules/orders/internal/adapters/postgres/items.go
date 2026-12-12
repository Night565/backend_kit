package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

const itemColumns = `id, order_id, variant_id, product_id, product_slug, product_title, variant_title,
	sku, cover_asset_id, quantity, unit_price_amount, compare_at_amount, line_total_amount, created_at`

type itemRepository struct {
	db database.DBTX
}

func (r *itemRepository) CreateMany(ctx context.Context, items []domain.Item) error {
	for _, item := range items {
		_, err := r.db.Exec(ctx, `
			INSERT INTO orders_items (
				id, order_id, variant_id, product_id, product_slug, product_title, variant_title,
				sku, cover_asset_id, quantity, unit_price_amount, compare_at_amount, line_total_amount, created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			item.ID,
			item.OrderID,
			item.VariantID,
			item.ProductID,
			item.ProductSlug,
			item.ProductTitle,
			item.VariantTitle,
			item.SKU,
			item.CoverAssetID,
			item.Quantity,
			item.UnitPriceAmount,
			item.CompareAtAmount,
			item.LineTotalAmount,
			item.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("postgres: create order item: %w", err)
		}
	}
	return nil
}

func (r *itemRepository) ListByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.Item, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+itemColumns+`
		FROM orders_items
		WHERE order_id = $1
		ORDER BY id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list order items: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Item, 0)
	for rows.Next() {
		var item domain.Item
		if err := rows.Scan(
			&item.ID,
			&item.OrderID,
			&item.VariantID,
			&item.ProductID,
			&item.ProductSlug,
			&item.ProductTitle,
			&item.VariantTitle,
			&item.SKU,
			&item.CoverAssetID,
			&item.Quantity,
			&item.UnitPriceAmount,
			&item.CompareAtAmount,
			&item.LineTotalAmount,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("postgres: scan order item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate order items: %w", err)
	}
	return items, nil
}

var _ ports.ItemRepository = (*itemRepository)(nil)
