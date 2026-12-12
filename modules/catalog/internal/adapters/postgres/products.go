package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type productRepository struct {
	db database.DBTX
}

func (r *productRepository) Insert(ctx context.Context, product domain.Product) (domain.Product, error) {
	attributes, options, seo, err := encodeProductFields(product)
	if err != nil {
		return domain.Product{}, err
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO catalog_products (
			id, slug, title, short_description, description, status, currency,
			featured, attributes, options, seo, price_from_amount, price_to_amount,
			published_at, version, created_by, created_at, updated_at, archived_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`,
		product.ID,
		product.Slug,
		product.Title,
		product.ShortDescription,
		product.Description,
		product.Status.String(),
		product.Currency,
		product.Featured,
		string(attributes),
		string(options),
		string(seo),
		product.PriceFromAmount,
		product.PriceToAmount,
		product.PublishedAt,
		product.Version,
		product.CreatedBy,
		product.CreatedAt,
		product.UpdatedAt,
		product.ArchivedAt,
	)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return domain.Product{}, ports.ErrSlugTaken
		}
		return domain.Product{}, fmt.Errorf("postgres: insert catalog product: %w", err)
	}

	if err := r.replaceCategories(ctx, product.ID, product.CategoryIDs); err != nil {
		return domain.Product{}, err
	}
	if err := r.replaceImages(ctx, product.ID, product.Images); err != nil {
		return domain.Product{}, err
	}
	if err := r.upsertVariants(ctx, product.ID, product.Variants); err != nil {
		return domain.Product{}, err
	}
	return r.Get(ctx, product.ID)
}

func (r *productRepository) Get(ctx context.Context, id uuid.UUID) (domain.Product, error) {
	row := r.db.QueryRow(ctx, `SELECT `+productColumns+` FROM catalog_products p WHERE p.id = $1`, id)
	product, err := scanProduct(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Product{}, ports.ErrNotFound
		}
		return domain.Product{}, fmt.Errorf("postgres: get catalog product: %w", err)
	}
	return r.hydrate(ctx, product, false)
}

func (r *productRepository) GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Product, error) {
	row := r.db.QueryRow(ctx, `SELECT `+productColumns+` FROM catalog_products p WHERE p.id = $1 FOR UPDATE`, id)
	product, err := scanProduct(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Product{}, ports.ErrNotFound
		}
		return domain.Product{}, fmt.Errorf("postgres: lock catalog product: %w", err)
	}
	return r.hydrate(ctx, product, false)
}

func (r *productRepository) GetPublished(ctx context.Context, slug string, now time.Time) (domain.Product, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+productColumns+`
		FROM catalog_products p
		WHERE p.slug = $1 AND p.status = 'published' AND p.published_at <= $2`, slug, now)
	product, err := scanProduct(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Product{}, ports.ErrNotFound
		}
		return domain.Product{}, fmt.Errorf("postgres: get published catalog product: %w", err)
	}
	return r.hydrate(ctx, product, true)
}

func (r *productRepository) Update(ctx context.Context, product domain.Product, expectedVersion int64) (domain.Product, error) {
	attributes, options, seo, err := encodeProductFields(product)
	if err != nil {
		return domain.Product{}, err
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE catalog_products p
		SET slug = $2, title = $3, short_description = $4, description = $5,
			featured = $6, attributes = $7, options = $8, seo = $9,
			price_from_amount = $10, price_to_amount = $11,
			version = version + 1, updated_at = $12
		WHERE p.id = $1 AND p.version = $13 AND p.status <> 'archived'`,
		product.ID,
		product.Slug,
		product.Title,
		product.ShortDescription,
		product.Description,
		product.Featured,
		string(attributes),
		string(options),
		string(seo),
		product.PriceFromAmount,
		product.PriceToAmount,
		product.UpdatedAt,
		expectedVersion,
	)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return domain.Product{}, ports.ErrSlugTaken
		}
		return domain.Product{}, fmt.Errorf("postgres: update catalog product: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.Product{}, r.missingOrConflict(ctx, product.ID)
	}

	if err := r.replaceCategories(ctx, product.ID, product.CategoryIDs); err != nil {
		return domain.Product{}, err
	}
	if err := r.replaceImages(ctx, product.ID, product.Images); err != nil {
		return domain.Product{}, err
	}
	if err := r.upsertVariants(ctx, product.ID, product.Variants); err != nil {
		return domain.Product{}, err
	}
	return r.Get(ctx, product.ID)
}

func (r *productRepository) MarkPublished(ctx context.Context, id uuid.UUID, expectedVersion int64, publishedAt, at time.Time) (domain.Product, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE catalog_products p
		SET status = 'published', published_at = $2, archived_at = NULL,
			version = version + 1, updated_at = $3
		WHERE p.id = $1 AND p.version = $4 AND p.status <> 'archived'`,
		id, publishedAt, at, expectedVersion)
	if err != nil {
		return domain.Product{}, fmt.Errorf("postgres: publish catalog product: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.Product{}, r.missingOrConflict(ctx, id)
	}
	return r.Get(ctx, id)
}

func (r *productRepository) ClearPublication(ctx context.Context, id uuid.UUID, expectedVersion int64, status domain.Status, at time.Time) (domain.Product, error) {
	var archivedAt *time.Time
	if status == domain.StatusArchived {
		archivedAt = &at
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE catalog_products p
		SET status = $2, published_at = NULL, archived_at = $3,
			version = version + 1, updated_at = $4
		WHERE p.id = $1 AND p.version = $5`,
		id, status.String(), archivedAt, at, expectedVersion)
	if err != nil {
		return domain.Product{}, fmt.Errorf("postgres: clear catalog publication: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.Product{}, r.missingOrConflict(ctx, id)
	}
	return r.Get(ctx, id)
}

func (r *productRepository) Unarchive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Product, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE catalog_products p
		SET status = 'draft', published_at = NULL, archived_at = NULL,
			version = version + 1, updated_at = $2
		WHERE p.id = $1 AND p.version = $3 AND p.status = 'archived'`,
		id, at, expectedVersion)
	if err != nil {
		return domain.Product{}, fmt.Errorf("postgres: unarchive catalog product: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.Product{}, r.missingOrConflict(ctx, id)
	}
	return r.Get(ctx, id)
}

func (r *productRepository) PurgeArchived(ctx context.Context, olderThan time.Time, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM catalog_products
		WHERE id IN (
			SELECT id FROM catalog_products
			WHERE status = 'archived' AND archived_at < $1
			ORDER BY archived_at
			LIMIT $2
		)`, olderThan, limit)
	if err != nil {
		return 0, fmt.Errorf("postgres: purge archived catalog products: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *productRepository) hydrate(ctx context.Context, product domain.Product, public bool) (domain.Product, error) {
	categories, err := r.loadCategories(ctx, product.ID, public)
	if err != nil {
		return domain.Product{}, err
	}
	product.Categories = categories
	product.CategoryIDs = make([]uuid.UUID, 0, len(categories))
	for _, category := range categories {
		product.CategoryIDs = append(product.CategoryIDs, category.ID)
	}

	images, err := r.loadImages(ctx, product.ID)
	if err != nil {
		return domain.Product{}, err
	}
	product.Images = images

	variants, err := r.loadVariants(ctx, product.ID, public)
	if err != nil {
		return domain.Product{}, err
	}
	product.Variants = variants
	return product, nil
}

func (r *productRepository) loadCategories(ctx context.Context, productID uuid.UUID, public bool) ([]domain.CategorySummary, error) {
	query := `
		SELECT c.id, c.slug, c.title
		FROM catalog_product_categories pc
		JOIN catalog_categories c ON c.id = pc.category_id
		WHERE pc.product_id = $1
		ORDER BY pc.position, c.id`
	if public {
		query = `
			WITH RECURSIVE visible AS (
				SELECT c.id, c.slug, c.title
				FROM catalog_categories c
				WHERE c.parent_id IS NULL AND c.status = 'active'
				UNION ALL
				SELECT c.id, c.slug, c.title
				FROM catalog_categories c
				JOIN visible parent ON c.parent_id = parent.id
				WHERE c.status = 'active'
			)
			SELECT visible.id, visible.slug, visible.title
			FROM catalog_product_categories pc
			JOIN visible ON visible.id = pc.category_id
			WHERE pc.product_id = $1
			ORDER BY pc.position, visible.id`
	}
	rows, err := r.db.Query(ctx, query, productID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list product categories: %w", err)
	}
	defer rows.Close()

	categories := make([]domain.CategorySummary, 0)
	for rows.Next() {
		var category domain.CategorySummary
		if err := rows.Scan(&category.ID, &category.Slug, &category.Title); err != nil {
			return nil, fmt.Errorf("postgres: scan product category: %w", err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate product categories: %w", err)
	}
	return categories, nil
}

func (r *productRepository) loadImages(ctx context.Context, productID uuid.UUID) ([]domain.Image, error) {
	rows, err := r.db.Query(ctx, `
		SELECT asset_id, alt, position
		FROM catalog_product_images
		WHERE product_id = $1
		ORDER BY position, asset_id`, productID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list product images: %w", err)
	}
	defer rows.Close()

	images := make([]domain.Image, 0)
	for rows.Next() {
		image, err := scanImage(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan product image: %w", err)
		}
		images = append(images, image)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate product images: %w", err)
	}
	return images, nil
}

func (r *productRepository) loadVariants(ctx context.Context, productID uuid.UUID, public bool) ([]domain.Variant, error) {
	query := `SELECT ` + variantColumns + ` FROM catalog_product_variants v WHERE v.product_id = $1`
	if public {
		query += ` AND v.archived_at IS NULL`
	}
	query += ` ORDER BY v.position, v.id`

	rows, err := r.db.Query(ctx, query, productID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list product variants: %w", err)
	}
	defer rows.Close()

	variants := make([]domain.Variant, 0)
	for rows.Next() {
		variant, err := scanVariant(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan product variant: %w", err)
		}
		variants = append(variants, variant)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate product variants: %w", err)
	}
	return variants, nil
}

func (r *productRepository) replaceCategories(ctx context.Context, productID uuid.UUID, ids []uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM catalog_product_categories WHERE product_id = $1`, productID); err != nil {
		return fmt.Errorf("postgres: clear product categories: %w", err)
	}
	for position, categoryID := range ids {
		_, err := r.db.Exec(ctx, `
			INSERT INTO catalog_product_categories (product_id, category_id, position)
			VALUES ($1, $2, $3)`, productID, categoryID, position)
		if err != nil {
			if database.IsForeignKeyViolation(err) {
				return ports.ErrCategoryNotFound
			}
			return fmt.Errorf("postgres: insert product category: %w", err)
		}
	}
	return nil
}

func (r *productRepository) replaceImages(ctx context.Context, productID uuid.UUID, images []domain.Image) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM catalog_product_images WHERE product_id = $1`, productID); err != nil {
		return fmt.Errorf("postgres: clear product images: %w", err)
	}
	for _, image := range images {
		_, err := r.db.Exec(ctx, `
			INSERT INTO catalog_product_images (product_id, asset_id, alt, position)
			VALUES ($1, $2, $3, $4)`, productID, image.AssetID, image.Alt, image.Position)
		if err != nil {
			if database.IsUniqueViolation(err) {
				return ports.ErrConflict
			}
			return fmt.Errorf("postgres: insert product image: %w", err)
		}
	}
	return nil
}

func (r *productRepository) upsertVariants(ctx context.Context, productID uuid.UUID, variants []domain.Variant) error {
	for _, variant := range variants {
		optionValues, err := encodeJSON(variant.OptionValues)
		if err != nil {
			return err
		}
		tag, err := r.db.Exec(ctx, `
			INSERT INTO catalog_product_variants (
				id, product_id, sku, title, option_values, price_amount,
				compare_at_amount, available, position, archived_at,
				created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (id) DO UPDATE SET
				sku = EXCLUDED.sku,
				title = EXCLUDED.title,
				option_values = EXCLUDED.option_values,
				price_amount = EXCLUDED.price_amount,
				compare_at_amount = EXCLUDED.compare_at_amount,
				available = EXCLUDED.available,
				position = EXCLUDED.position,
				archived_at = EXCLUDED.archived_at,
				updated_at = EXCLUDED.updated_at
			WHERE catalog_product_variants.product_id = EXCLUDED.product_id`,
			variant.ID,
			productID,
			variant.SKU,
			variant.Title,
			string(optionValues),
			variant.PriceAmount,
			variant.CompareAtAmount,
			variant.Available,
			variant.Position,
			variant.ArchivedAt,
			variant.CreatedAt,
			variant.UpdatedAt,
		)
		if err != nil {
			if database.IsUniqueViolation(err) {
				return ports.ErrSKUTaken
			}
			return fmt.Errorf("postgres: upsert product variant: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ports.ErrVariantNotFound
		}
	}
	return nil
}

func (r *productRepository) missingOrConflict(ctx context.Context, id uuid.UUID) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM catalog_products WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check catalog product existence: %w", err)
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

func encodeProductFields(product domain.Product) ([]byte, []byte, []byte, error) {
	attributes, err := encodeJSON(product.Attributes)
	if err != nil {
		return nil, nil, nil, err
	}
	options, err := encodeJSON(product.Options)
	if err != nil {
		return nil, nil, nil, err
	}
	seo, err := encodeJSON(product.SEO)
	if err != nil {
		return nil, nil, nil, err
	}
	return attributes, options, seo, nil
}

var _ ports.ProductRepository = (*productRepository)(nil)
