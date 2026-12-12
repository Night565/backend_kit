package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
)

const categoryLockKey int64 = 0x636174616C6F67

type Store struct {
	db database.DBTX
	tx *database.TxManager
}

func NewStore(pool *pgxpool.Pool) (*Store, error) {
	if pool == nil {
		return nil, fmt.Errorf("postgres: pool is required")
	}
	return &Store{
		db: pool,
		tx: database.NewTxManager(pool),
	}, nil
}

func (s *Store) Categories() ports.CategoryRepository {
	return &categoryRepository{db: s.db}
}

func (s *Store) Products() ports.ProductRepository {
	return &productRepository{db: s.db}
}

func (s *Store) LockCategories(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, categoryLockKey); err != nil {
		return fmt.Errorf("postgres: lock catalog categories: %w", err)
	}
	return nil
}

func (s *Store) SitemapRefs(ctx context.Context, filter ports.SitemapRefFilter) ([]ports.SitemapRef, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 200
	}

	query := strings.Builder{}
	query.WriteString(`
		WITH RECURSIVE visible AS (
			SELECT c.id, c.slug, c.updated_at, c.seo
			FROM catalog_categories c
			WHERE c.parent_id IS NULL AND c.status = 'active'
			UNION ALL
			SELECT c.id, c.slug, c.updated_at, c.seo
			FROM catalog_categories c
			JOIN visible parent ON c.parent_id = parent.id
			WHERE c.status = 'active'
		), refs AS (
			SELECT 'product'::text AS kind, p.id, p.slug, p.updated_at,
				COALESCE((p.seo->>'noindex')::boolean, false) AS noindex
			FROM catalog_products p
			WHERE p.status = 'published' AND p.published_at <= $1
			UNION ALL
			SELECT 'category'::text AS kind, c.id, c.slug, c.updated_at,
				COALESCE((c.seo->>'noindex')::boolean, false) AS noindex
			FROM visible c
		)
		SELECT kind, id, slug, updated_at, noindex
		FROM refs`)

	args := []any{filter.Now}
	if filter.Cursor.Kind != "" && filter.Cursor.Slug != "" {
		args = append(args, filter.Cursor.Kind, filter.Cursor.Slug)
		fmt.Fprintf(&query, " WHERE (kind, slug) > ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, limit)
	fmt.Fprintf(&query, " ORDER BY kind, slug LIMIT $%d", len(args))

	rows, err := s.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list catalog sitemap refs: %w", err)
	}
	defer rows.Close()

	refs := make([]ports.SitemapRef, 0, limit)
	for rows.Next() {
		var ref ports.SitemapRef
		if err := rows.Scan(&ref.Kind, &ref.ID, &ref.Slug, &ref.UpdatedAt, &ref.NoIndex); err != nil {
			return nil, fmt.Errorf("postgres: scan catalog sitemap ref: %w", err)
		}
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate catalog sitemap refs: %w", err)
	}
	return refs, nil
}

func (s *Store) InTx(ctx context.Context, fn func(context.Context, ports.Store) error) error {
	if s.tx == nil {
		return fmt.Errorf("postgres: nested transactions are not supported")
	}
	return s.tx.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return fn(ctx, &Store{db: tx})
	})
}

var _ ports.Store = (*Store)(nil)
