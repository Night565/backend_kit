package catalog_test

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/catalog"
)

func TestCatalogMigrations(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	adminDB, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	defer func() { _ = adminDB.Close() }()

	schema := "catalog_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = adminDB.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}
	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	defer func() { _ = migrationDB.Close() }()

	runner, err := kitmigrations.NewMulti(migrationDB, []kitmigrations.Source{
		{Name: "catalog", FS: catalog.Migrations()},
	}, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		t.Fatalf("create migration runner: %v", err)
	}
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	for _, table := range []string{
		"catalog_categories",
		"catalog_products",
		"catalog_product_categories",
		"catalog_product_variants",
		"catalog_product_images",
	} {
		var exists bool
		if err := migrationDB.QueryRowContext(ctx,
			`SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = $1 AND table_name = $2
			)`, schema, table).Scan(&exists); err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if !exists {
			t.Fatalf("table %s is missing", table)
		}
	}

	now := time.Now().UTC()
	categoryID := uuid.New()
	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_categories (id, slug, title, created_at, updated_at)
		VALUES ($1, 'root', 'Root', $2, $2)`, categoryID, now); err != nil {
		t.Fatalf("insert category: %v", err)
	}

	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_categories (id, slug, title, status, created_at, updated_at)
		VALUES ($1, 'broken', 'Broken', 'archived', $2, $2)`, uuid.New(), now); database.SQLState(err) != "23514" {
		t.Fatalf("archived category error = %v, want check violation", err)
	}

	productID := uuid.New()
	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_products (id, slug, title, currency, created_at, updated_at)
		VALUES ($1, 'tshirt', 'T-Shirt', 'RUB', $2, $2)`, productID, now); err != nil {
		t.Fatalf("insert product: %v", err)
	}

	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_products (id, slug, title, status, currency, created_at, updated_at)
		VALUES ($1, 'published-without-date', 'Broken', 'published', 'RUB', $2, $2)`,
		uuid.New(), now); database.SQLState(err) != "23514" {
		t.Fatalf("published product error = %v, want check violation", err)
	}

	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_products (
			id, slug, title, currency, price_from_amount, price_to_amount, created_at, updated_at
		)
		VALUES ($1, 'bad-price', 'Broken', 'RUB', 200, 100, $2, $2)`,
		uuid.New(), now); database.SQLState(err) != "23514" {
		t.Fatalf("price range error = %v, want check violation", err)
	}

	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_product_variants (
			id, product_id, sku, price_amount, created_at, updated_at
		)
		VALUES ($1, $2, 'SKU-1', 100, $3, $3)`, uuid.New(), productID, now); err != nil {
		t.Fatalf("insert variant: %v", err)
	}

	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_product_variants (
			id, product_id, sku, price_amount, created_at, updated_at
		)
		VALUES ($1, $2, 'sku-1', 100, $3, $3)`, uuid.New(), productID, now); database.SQLState(err) != "23505" {
		t.Fatalf("duplicate sku error = %v, want unique violation", err)
	}

	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_product_variants (
			id, product_id, sku, price_amount, archived_at, created_at, updated_at
		)
		VALUES ($1, $2, 'sku-1', 100, $3, $3, $3)`, uuid.New(), productID, now); err != nil {
		t.Fatalf("insert archived variant: %v", err)
	}
}

func dsnWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("search_path", schema+",public")
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}
