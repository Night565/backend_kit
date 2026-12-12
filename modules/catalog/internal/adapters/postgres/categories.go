package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type categoryRepository struct {
	db database.DBTX
}

func (r *categoryRepository) Insert(ctx context.Context, category domain.Category) (domain.Category, error) {
	seo, err := encodeJSON(category.SEO)
	if err != nil {
		return domain.Category{}, err
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO catalog_categories (
			id, parent_id, slug, title, description, cover_asset_id, seo,
			position, status, version, created_at, updated_at, archived_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		category.ID,
		category.ParentID,
		category.Slug,
		category.Title,
		category.Description,
		category.CoverAssetID,
		string(seo),
		category.Position,
		category.Status.String(),
		category.Version,
		category.CreatedAt,
		category.UpdatedAt,
		category.ArchivedAt,
	)
	if err != nil {
		switch {
		case database.IsUniqueViolation(err):
			return domain.Category{}, ports.ErrSlugTaken
		case database.IsForeignKeyViolation(err):
			return domain.Category{}, ports.ErrCategoryNotFound
		default:
			return domain.Category{}, fmt.Errorf("postgres: insert catalog category: %w", err)
		}
	}
	return category, nil
}

func (r *categoryRepository) Get(ctx context.Context, id uuid.UUID) (domain.Category, error) {
	row := r.db.QueryRow(ctx, `SELECT `+categoryColumns+` FROM catalog_categories c WHERE c.id = $1`, id)
	category, err := scanCategory(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Category{}, ports.ErrNotFound
		}
		return domain.Category{}, fmt.Errorf("postgres: get catalog category: %w", err)
	}
	return category, nil
}

func (r *categoryRepository) GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Category, error) {
	row := r.db.QueryRow(ctx, `SELECT `+categoryColumns+` FROM catalog_categories c WHERE c.id = $1 FOR UPDATE`, id)
	category, err := scanCategory(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Category{}, ports.ErrNotFound
		}
		return domain.Category{}, fmt.Errorf("postgres: lock catalog category: %w", err)
	}
	return category, nil
}

func (r *categoryRepository) List(ctx context.Context, filter ports.CategoryListFilter) ([]domain.Category, error) {
	query := strings.Builder{}
	query.WriteString(`SELECT ` + categoryColumns + ` FROM catalog_categories c`)
	args := make([]any, 0, 1)
	if filter.Status != nil {
		args = append(args, filter.Status.String())
		fmt.Fprintf(&query, " WHERE c.status = $%d", len(args))
	}
	query.WriteString(" ORDER BY c.parent_id NULLS FIRST, c.position, c.id")

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list catalog categories: %w", err)
	}
	defer rows.Close()

	categories := make([]domain.Category, 0)
	for rows.Next() {
		category, err := scanCategory(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan catalog category: %w", err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate catalog categories: %w", err)
	}
	return categories, nil
}

func (r *categoryRepository) Update(ctx context.Context, category domain.Category, expectedVersion int64) (domain.Category, error) {
	seo, err := encodeJSON(category.SEO)
	if err != nil {
		return domain.Category{}, err
	}
	row := r.db.QueryRow(ctx, `
		UPDATE catalog_categories c
		SET parent_id = $2, slug = $3, title = $4, description = $5,
			cover_asset_id = $6, seo = $7, position = $8, status = $9,
			archived_at = NULL, version = version + 1, updated_at = $10
		WHERE c.id = $1 AND c.version = $11 AND c.status <> 'archived'
		RETURNING `+categoryColumns,
		category.ID,
		category.ParentID,
		category.Slug,
		category.Title,
		category.Description,
		category.CoverAssetID,
		string(seo),
		category.Position,
		category.Status.String(),
		category.UpdatedAt,
		expectedVersion,
	)
	updated, err := scanCategory(row)
	if err != nil {
		switch {
		case database.IsUniqueViolation(err):
			return domain.Category{}, ports.ErrSlugTaken
		case database.IsForeignKeyViolation(err):
			return domain.Category{}, ports.ErrCategoryNotFound
		case database.IsNotFound(err):
			return domain.Category{}, r.missingOrConflict(ctx, category.ID)
		default:
			return domain.Category{}, fmt.Errorf("postgres: update catalog category: %w", err)
		}
	}
	return updated, nil
}

func (r *categoryRepository) Archive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Category, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE catalog_categories c
		SET status = 'archived', archived_at = $2, version = version + 1, updated_at = $2
		WHERE c.id = $1 AND c.version = $3
		RETURNING `+categoryColumns,
		id, at, expectedVersion,
	)
	updated, err := scanCategory(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Category{}, r.missingOrConflict(ctx, id)
		}
		return domain.Category{}, fmt.Errorf("postgres: archive catalog category: %w", err)
	}
	return updated, nil
}

func (r *categoryRepository) Unarchive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Category, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE catalog_categories c
		SET status = 'hidden', archived_at = NULL, version = version + 1, updated_at = $2
		WHERE c.id = $1 AND c.version = $3 AND c.status = 'archived'
		RETURNING `+categoryColumns,
		id, at, expectedVersion,
	)
	updated, err := scanCategory(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Category{}, r.missingOrConflict(ctx, id)
		}
		return domain.Category{}, fmt.Errorf("postgres: unarchive catalog category: %w", err)
	}
	return updated, nil
}

func (r *categoryRepository) PublicTree(ctx context.Context) ([]ports.CategoryNode, error) {
	rows, err := r.db.Query(ctx, `
		WITH RECURSIVE visible AS (
			SELECT `+categoryColumns+`
			FROM catalog_categories c
			WHERE c.parent_id IS NULL AND c.status = 'active'
			UNION ALL
			SELECT `+categoryColumns+`
			FROM catalog_categories c
			JOIN visible parent ON c.parent_id = parent.id
			WHERE c.status = 'active'
		)
		SELECT `+categoryColumns+`
		FROM visible c
		ORDER BY c.parent_id NULLS FIRST, c.position, c.id`)
	if err != nil {
		return nil, fmt.Errorf("postgres: list visible catalog categories: %w", err)
	}
	defer rows.Close()

	categories := make([]domain.Category, 0)
	for rows.Next() {
		category, err := scanCategory(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan visible catalog category: %w", err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate visible catalog categories: %w", err)
	}
	return buildCategoryNodes(categories, uuid.Nil), nil
}

func (r *categoryRepository) GetPublic(ctx context.Context, slug string) (ports.PublicCategory, error) {
	row := r.db.QueryRow(ctx, `SELECT `+categoryColumns+` FROM catalog_categories c WHERE c.slug = $1`, slug)
	category, err := scanCategory(row)
	if err != nil {
		if database.IsNotFound(err) {
			return ports.PublicCategory{}, ports.ErrNotFound
		}
		return ports.PublicCategory{}, fmt.Errorf("postgres: get public catalog category: %w", err)
	}
	if category.Status != domain.CategoryStatusActive {
		return ports.PublicCategory{}, ports.ErrNotFound
	}

	ancestors, err := r.Ancestors(ctx, category.ID)
	if err != nil {
		return ports.PublicCategory{}, err
	}
	for _, ancestor := range ancestors {
		if ancestor.Status != domain.CategoryStatusActive {
			return ports.PublicCategory{}, ports.ErrNotFound
		}
	}

	children, err := r.publicDescendants(ctx, category.ID)
	if err != nil {
		return ports.PublicCategory{}, err
	}
	return ports.PublicCategory{
		Category:    category,
		Breadcrumbs: ancestors,
		Children:    buildCategoryNodes(children, category.ID),
	}, nil
}

func (r *categoryRepository) Ancestors(ctx context.Context, id uuid.UUID) ([]domain.Category, error) {
	rows, err := r.db.Query(ctx, `
		WITH RECURSIVE chain AS (
			SELECT `+categoryColumns+`, 1 AS depth
			FROM catalog_categories c
			WHERE c.id = $1
			UNION ALL
			SELECT `+categoryColumns+`, chain.depth + 1
			FROM catalog_categories c
			JOIN chain ON c.id = chain.parent_id
		)
		SELECT `+categoryColumns+`
		FROM chain c
		ORDER BY c.depth DESC`, id)
	if err != nil {
		return nil, fmt.Errorf("postgres: list catalog category ancestors: %w", err)
	}
	defer rows.Close()

	ancestors := make([]domain.Category, 0)
	for rows.Next() {
		category, err := scanCategory(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan catalog category ancestor: %w", err)
		}
		ancestors = append(ancestors, category)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate catalog category ancestors: %w", err)
	}
	return ancestors, nil
}

func (r *categoryRepository) Depth(ctx context.Context, parentID *uuid.UUID) (int, error) {
	if parentID == nil {
		return 0, nil
	}
	var depth int
	if err := r.db.QueryRow(ctx, `
		WITH RECURSIVE chain AS (
			SELECT c.id, c.parent_id, 1 AS depth
			FROM catalog_categories c
			WHERE c.id = $1
			UNION ALL
			SELECT c.id, c.parent_id, chain.depth + 1
			FROM catalog_categories c
			JOIN chain ON c.id = chain.parent_id
		)
		SELECT COALESCE(MAX(depth), 0) FROM chain`, *parentID).Scan(&depth); err != nil {
		return 0, fmt.Errorf("postgres: get catalog category depth: %w", err)
	}
	return depth, nil
}

func (r *categoryRepository) IsDescendant(ctx context.Context, ancestorID, candidateID uuid.UUID) (bool, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, `
		WITH RECURSIVE chain AS (
			SELECT c.id, c.parent_id
			FROM catalog_categories c
			WHERE c.id = $2
			UNION ALL
			SELECT c.id, c.parent_id
			FROM catalog_categories c
			JOIN chain ON c.id = chain.parent_id
		)
		SELECT EXISTS (SELECT 1 FROM chain WHERE id = $1)`, ancestorID, candidateID).Scan(&exists); err != nil {
		return false, fmt.Errorf("postgres: check catalog category descendant: %w", err)
	}
	return exists, nil
}

func (r *categoryRepository) ExistsAll(ctx context.Context, ids []uuid.UUID) (bool, error) {
	if len(ids) == 0 {
		return true, nil
	}
	var exists bool
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) = $1 FROM catalog_categories WHERE id = ANY($2::uuid[])`,
		len(ids), ids).Scan(&exists); err != nil {
		return false, fmt.Errorf("postgres: check catalog categories: %w", err)
	}
	return exists, nil
}

func (r *categoryRepository) PurgeArchived(ctx context.Context, olderThan time.Time, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM catalog_categories
		WHERE id IN (
			SELECT c.id
			FROM catalog_categories c
			WHERE c.status = 'archived' AND c.archived_at < $1
				AND NOT EXISTS (SELECT 1 FROM catalog_categories child WHERE child.parent_id = c.id)
				AND NOT EXISTS (SELECT 1 FROM catalog_product_categories pc WHERE pc.category_id = c.id)
			ORDER BY c.archived_at
			LIMIT $2
		)`, olderThan, limit)
	if err != nil {
		return 0, fmt.Errorf("postgres: purge archived catalog categories: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *categoryRepository) publicDescendants(ctx context.Context, parentID uuid.UUID) ([]domain.Category, error) {
	rows, err := r.db.Query(ctx, `
		WITH RECURSIVE descendants AS (
			SELECT `+categoryColumns+`
			FROM catalog_categories c
			WHERE c.parent_id = $1 AND c.status = 'active'
			UNION ALL
			SELECT `+categoryColumns+`
			FROM catalog_categories c
			JOIN descendants parent ON c.parent_id = parent.id
			WHERE c.status = 'active'
		)
		SELECT `+categoryColumns+`
		FROM descendants c
		ORDER BY c.position, c.id`, parentID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list public catalog category children: %w", err)
	}
	defer rows.Close()

	categories := make([]domain.Category, 0)
	for rows.Next() {
		category, err := scanCategory(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan public catalog category child: %w", err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate public catalog category children: %w", err)
	}
	return categories, nil
}

func (r *categoryRepository) missingOrConflict(ctx context.Context, id uuid.UUID) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM catalog_categories WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check catalog category existence: %w", err)
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

func buildCategoryNodes(categories []domain.Category, root uuid.UUID) []ports.CategoryNode {
	byParent := make(map[uuid.UUID][]domain.Category, len(categories))
	for _, category := range categories {
		parent := uuid.Nil
		if category.ParentID != nil {
			parent = *category.ParentID
		}
		byParent[parent] = append(byParent[parent], category)
	}

	var build func(uuid.UUID) []ports.CategoryNode
	build = func(parent uuid.UUID) []ports.CategoryNode {
		children := byParent[parent]
		nodes := make([]ports.CategoryNode, 0, len(children))
		for _, category := range children {
			id := category.ID
			nodes = append(nodes, ports.CategoryNode{
				Category: category,
				Children: build(id),
			})
		}
		return nodes
	}
	return build(root)
}

var _ ports.CategoryRepository = (*categoryRepository)(nil)
