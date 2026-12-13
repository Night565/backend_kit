package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

const productListColumns = `p.id, p.slug, p.title, p.short_description, p.status,
	p.currency, p.featured, p.price_from_amount, p.price_to_amount,
	p.published_at, p.updated_at, p.version,
	EXISTS (
		SELECT 1 FROM catalog_product_variants v
		WHERE v.product_id = p.id AND v.archived_at IS NULL AND v.available
	) AS available,
	(
		SELECT i.asset_id FROM catalog_product_images i
		WHERE i.product_id = p.id
		ORDER BY i.position, i.asset_id
		LIMIT 1
	) AS cover_asset_id`

func (r *productRepository) List(ctx context.Context, filter ports.ProductListFilter) ([]ports.ProductListItem, error) {
	query, args, err := r.buildListQuery(ctx, filter)
	if err != nil {
		return nil, err
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list catalog products: %w", err)
	}
	defer rows.Close()

	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	products := make([]ports.ProductListItem, 0, limit)
	for rows.Next() {
		item, err := scanProductListItem(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan catalog product list item: %w", err)
		}
		products = append(products, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate catalog products: %w", err)
	}
	return products, nil
}

func (r *productRepository) buildListQuery(ctx context.Context, filter ports.ProductListFilter) (string, []any, error) {
	query := strings.Builder{}
	args := make([]any, 0, 14)
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.CategorySlug != "" {
		categoryID, err := r.resolveCategoryID(ctx, filter.CategorySlug, filter.Public)
		if err != nil {
			return "", nil, err
		}
		args = append(args, categoryID)
		query.WriteString(`WITH RECURSIVE subtree AS (
			SELECT c.id FROM catalog_categories c WHERE c.id = $1
			UNION ALL
			SELECT c.id FROM catalog_categories c JOIN subtree parent ON c.parent_id = parent.id`)
		if filter.Public {
			query.WriteString(` WHERE c.status = 'active'`)
		}
		query.WriteString(`) `)
	}

	query.WriteString(`SELECT ` + productListColumns + ` FROM catalog_products p WHERE `)
	conditions := make([]string, 0, 10)

	if filter.Public {
		conditions = append(conditions,
			"p.status = 'published'",
			"p.published_at <= "+addArg(filter.Now),
		)
	} else {
		switch filter.Status {
		case domain.EffectiveStatusDraft:
			conditions = append(conditions, "p.status = 'draft'")
		case domain.EffectiveStatusScheduled:
			conditions = append(conditions, "p.status = 'published'", "p.published_at > "+addArg(filter.Now))
		case domain.EffectiveStatusPublished:
			conditions = append(conditions, "p.status = 'published'", "p.published_at <= "+addArg(filter.Now))
		case domain.EffectiveStatusArchived:
			conditions = append(conditions, "p.status = 'archived'")
		default:
			conditions = append(conditions, "p.status <> 'archived'")
		}
	}

	if filter.CategorySlug != "" {
		conditions = append(conditions, `EXISTS (
			SELECT 1 FROM catalog_product_categories pc
			WHERE pc.product_id = p.id AND pc.category_id IN (SELECT id FROM subtree)
		)`)
	}
	if filter.Query != "" {
		pattern := addArg(likePattern(filter.Query))
		conditions = append(conditions, `(p.title ILIKE `+pattern+` ESCAPE '\' OR EXISTS (
			SELECT 1 FROM catalog_product_variants v
			WHERE v.product_id = p.id AND v.archived_at IS NULL
				AND v.sku ILIKE `+pattern+` ESCAPE '\'
		))`)
	}
	if filter.MinPrice != nil {
		conditions = append(conditions, "p.price_to_amount >= "+addArg(*filter.MinPrice))
	}
	if filter.MaxPrice != nil {
		conditions = append(conditions, "p.price_from_amount <= "+addArg(*filter.MaxPrice))
	}
	if filter.Available != nil {
		expression := `EXISTS (
			SELECT 1 FROM catalog_product_variants v
			WHERE v.product_id = p.id AND v.archived_at IS NULL AND v.available
		)`
		if !*filter.Available {
			expression = "NOT " + expression
		}
		conditions = append(conditions, expression)
	}
	if filter.Featured != nil {
		conditions = append(conditions, "p.featured = "+addArg(*filter.Featured))
	}

	if filter.Cursor.ID != uuid.Nil {
		switch filter.Sort {
		case domain.ProductSortNew:
			if !filter.Cursor.Time.IsZero() {
				at := addArg(filter.Cursor.Time)
				id := addArg(filter.Cursor.ID)
				if filter.Public {
					conditions = append(conditions, fmt.Sprintf("(p.published_at, p.id) < (%s, %s)", at, id))
				} else {
					conditions = append(conditions, fmt.Sprintf("(p.updated_at, p.id) < (%s, %s)", at, id))
				}
			}
		case domain.ProductSortPriceAsc:
			price := addArg(filter.Cursor.Price)
			id := addArg(filter.Cursor.ID)
			conditions = append(conditions, fmt.Sprintf("(COALESCE(p.price_from_amount, 0), p.id) > (%s, %s)", price, id))
		case domain.ProductSortPriceDesc:
			price := addArg(filter.Cursor.Price)
			id := addArg(filter.Cursor.ID)
			conditions = append(conditions, fmt.Sprintf("(COALESCE(p.price_from_amount, 0), p.id) < (%s, %s)", price, id))
		case domain.ProductSortTitle:
			title := addArg(filter.Cursor.Title)
			id := addArg(filter.Cursor.ID)
			conditions = append(conditions, fmt.Sprintf("(lower(p.title), p.id) > (%s, %s)", title, id))
		}
	}

	query.WriteString(strings.Join(conditions, " AND "))
	switch filter.Sort {
	case domain.ProductSortPriceAsc:
		query.WriteString(" ORDER BY COALESCE(p.price_from_amount, 0) ASC, p.id ASC")
	case domain.ProductSortPriceDesc:
		query.WriteString(" ORDER BY COALESCE(p.price_from_amount, 0) DESC, p.id DESC")
	case domain.ProductSortTitle:
		query.WriteString(" ORDER BY lower(p.title) ASC, p.id ASC")
	default:
		if filter.Public {
			query.WriteString(" ORDER BY p.published_at DESC, p.id DESC")
		} else {
			query.WriteString(" ORDER BY p.updated_at DESC, p.id DESC")
		}
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	query.WriteString(" LIMIT " + addArg(limit))

	return query.String(), args, nil
}

func (r *productRepository) resolveCategoryID(ctx context.Context, slug string, public bool) (uuid.UUID, error) {
	var (
		id     uuid.UUID
		status string
	)
	if err := r.db.QueryRow(ctx,
		`SELECT id, status FROM catalog_categories WHERE slug = $1`, slug).Scan(&id, &status); err != nil {
		if database.IsNotFound(err) {
			return uuid.Nil, ports.ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("postgres: resolve catalog category: %w", err)
	}
	if !public {
		return id, nil
	}
	if status != string(domain.CategoryStatusActive) {
		return uuid.Nil, ports.ErrNotFound
	}

	var visible bool
	if err := r.db.QueryRow(ctx, `
		WITH RECURSIVE chain AS (
			SELECT c.id, c.parent_id, c.status
			FROM catalog_categories c
			WHERE c.id = $1
			UNION ALL
			SELECT c.id, c.parent_id, c.status
			FROM catalog_categories c
			JOIN chain ON c.id = chain.parent_id
		)
		SELECT COALESCE(bool_and(status = 'active'), false) FROM chain`, id).Scan(&visible); err != nil {
		return uuid.Nil, fmt.Errorf("postgres: check catalog category visibility: %w", err)
	}
	if !visible {
		return uuid.Nil, ports.ErrNotFound
	}
	return id, nil
}
