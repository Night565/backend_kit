package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
)

func (r *productRepository) VariantsByIDs(ctx context.Context, ids []uuid.UUID, now time.Time) ([]ports.VariantSnapshot, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := r.db.Query(ctx, `
		SELECT
			v.id,
			v.product_id,
			p.slug,
			p.title,
			v.title,
			v.sku,
			v.price_amount,
			v.compare_at_amount,
			p.currency,
			(
				p.status = 'published'
				AND p.published_at IS NOT NULL
				AND p.published_at <= $2
				AND v.archived_at IS NULL
				AND v.available
			) AS available,
			(
				SELECT i.asset_id
				FROM catalog_product_images i
				WHERE i.product_id = p.id
				ORDER BY i.position, i.asset_id
				LIMIT 1
			) AS cover_asset_id
		FROM catalog_product_variants v
		JOIN catalog_products p ON p.id = v.product_id
		WHERE v.id = ANY($1)`, ids, now)
	if err != nil {
		return nil, fmt.Errorf("postgres: lookup catalog variants: %w", err)
	}
	defer rows.Close()

	variants := make([]ports.VariantSnapshot, 0, len(ids))
	for rows.Next() {
		var variant ports.VariantSnapshot
		if err := rows.Scan(
			&variant.ID,
			&variant.ProductID,
			&variant.ProductSlug,
			&variant.ProductTitle,
			&variant.Title,
			&variant.SKU,
			&variant.PriceAmount,
			&variant.CompareAtAmount,
			&variant.Currency,
			&variant.Available,
			&variant.CoverAssetID,
		); err != nil {
			return nil, fmt.Errorf("postgres: scan catalog variant snapshot: %w", err)
		}
		variants = append(variants, variant)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate catalog variant snapshots: %w", err)
	}
	return variants, nil
}
