package postgres

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
	catalogmigrations "github.com/Night565/backend_kit/modules/catalog/migrations"
)

func BenchmarkProductList(b *testing.B) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		b.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	pool := benchmarkStore(b, ctx, dsn)
	repository := &productRepository{db: pool}
	now := time.Now().UTC()

	filters := []struct {
		name   string
		filter ports.ProductListFilter
	}{
		{
			name:   "public",
			filter: ports.ProductListFilter{Public: true, Sort: domain.ProductSortNew, Now: now, Limit: 50},
		},
		{
			name:   "admin",
			filter: ports.ProductListFilter{Sort: domain.ProductSortNew, Now: now, Limit: 50},
		},
		{
			name:   "public_category",
			filter: ports.ProductListFilter{Public: true, CategorySlug: "bench-category", Sort: domain.ProductSortNew, Now: now, Limit: 50},
		},
	}

	for _, tc := range filters {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := repository.List(ctx, tc.filter); err != nil {
					b.Fatalf("List: %v", err)
				}
			}
		})
	}
}

func benchmarkStore(tb testing.TB, ctx context.Context, dsn string) *pgxpool.Pool {
	tb.Helper()

	adminDB, err := database.OpenSQL(dsn)
	if err != nil {
		tb.Fatalf("open admin database: %v", err)
	}
	tb.Cleanup(func() { _ = adminDB.Close() })

	schema := "catalog_bench_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		tb.Fatalf("create schema: %v", err)
	}
	tb.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	})

	testDSN, err := benchmarkDSN(dsn, schema)
	if err != nil {
		tb.Fatalf("build dsn: %v", err)
	}
	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		tb.Fatalf("open migration database: %v", err)
	}
	defer func() { _ = migrationDB.Close() }()

	runner, err := kitmigrations.NewMulti(migrationDB, []kitmigrations.Source{
		{Name: "catalog", FS: catalogmigrations.FS},
	}, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		tb.Fatalf("create migration runner: %v", err)
	}
	if _, err := runner.Up(ctx); err != nil {
		tb.Fatalf("apply migrations: %v", err)
	}

	pool, err := database.Open(ctx, database.Config{DSN: testDSN, MaxConns: 4})
	if err != nil {
		tb.Fatalf("open pool: %v", err)
	}
	tb.Cleanup(pool.Close)

	now := time.Now().UTC()
	categoryID := uuid.New()
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO catalog_categories (id, slug, title, created_at, updated_at)
		VALUES ($1, 'bench-category', 'Benchmark', $2, $2)`, categoryID, now)

	const products = 1000
	for index := 0; index < products; index++ {
		productID := uuid.New()
		slug := fmt.Sprintf("bench-product-%04d", index)
		publishedAt := now.Add(-time.Duration(index) * time.Minute)
		batch.Queue(`INSERT INTO catalog_products (
				id, slug, title, status, currency, price_from_amount, price_to_amount,
				published_at, created_at, updated_at
			) VALUES ($1, $2, $3, 'published', 'RUB', 1000, 2000, $4, $5, $5)`,
			productID, slug, "Benchmark product", publishedAt, now)
		batch.Queue(`INSERT INTO catalog_product_variants (
				id, product_id, sku, title, price_amount, available, created_at, updated_at
			) VALUES ($1, $2, $3, 'Variant', 1000, true, $4, $4)`,
			uuid.New(), productID, fmt.Sprintf("BENCH-%04d", index), now)
		batch.Queue(`INSERT INTO catalog_product_categories (product_id, category_id)
			VALUES ($1, $2)`, productID, categoryID)
	}

	results := pool.SendBatch(ctx, batch)
	for range batch.Len() {
		if _, err := results.Exec(); err != nil {
			_ = results.Close()
			tb.Fatalf("seed catalog: %v", err)
		}
	}
	if err := results.Close(); err != nil {
		tb.Fatalf("close seed batch: %v", err)
	}
	return pool
}

func benchmarkDSN(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("search_path", schema+",public")
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}
