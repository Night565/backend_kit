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
	"github.com/Night565/backend_kit/modules/catalog/catalogcheck"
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

func TestCatalogVariantsLookup(t *testing.T) {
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

	schema := "catalog_variants_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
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

	pool, err := database.Open(ctx, database.Config{DSN: testDSN})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	module, err := catalog.New(catalog.Config{
		DB:       pool,
		Logger:   logger.Nop(),
		Access:   allowAll{},
		Currency: "RUB",
		CSRF:     catalog.CSRFConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("catalog.New: %v", err)
	}

	actorID := uuid.New()
	createdCategory, err := module.CreateCategory(ctx, catalog.CreateCategoryInput{
		ActorID: actorID,
		CategoryInput: catalogcheck.CategoryInput{
			Slug:  "seed-category",
			Title: "Seed category",
		},
	})
	if err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	createdProduct, err := module.CreateProduct(ctx, catalog.CreateProductInput{
		ActorID: actorID,
		ProductInput: catalogcheck.ProductInput{
			Slug:        "seed-product",
			Title:       "Seed product",
			CategoryIDs: []uuid.UUID{createdCategory.ID},
			Variants: []catalogcheck.VariantDraft{{
				SKU:         "SEED-1",
				PriceAmount: 1000,
				Available:   true,
			}},
		},
	})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	if createdProduct.Status != "draft" || createdProduct.Version != 1 || createdProduct.PriceFromAmount == nil {
		t.Fatalf("created product = %+v", createdProduct)
	}

	now := time.Now().UTC()
	publishedAt := now.Add(-time.Hour)
	publishedProductID := uuid.New()
	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_products (
			id, slug, title, status, currency, published_at, created_at, updated_at
		)
		VALUES ($1, 'published', 'Published', 'published', 'RUB', $2, $3, $3)`,
		publishedProductID, publishedAt, now); err != nil {
		t.Fatalf("insert published product: %v", err)
	}

	availableID := uuid.New()
	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_product_variants (
			id, product_id, sku, title, price_amount, compare_at_amount, available, created_at, updated_at
		)
		VALUES ($1, $2, 'PUB-A', 'Black', 1000, 1200, true, $3, $3)`,
		availableID, publishedProductID, now); err != nil {
		t.Fatalf("insert available variant: %v", err)
	}

	unavailableID := uuid.New()
	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_product_variants (
			id, product_id, sku, title, price_amount, available, created_at, updated_at
		)
		VALUES ($1, $2, 'PUB-B', 'White', 1100, false, $3, $3)`,
		unavailableID, publishedProductID, now); err != nil {
		t.Fatalf("insert unavailable variant: %v", err)
	}

	archivedID := uuid.New()
	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_product_variants (
			id, product_id, sku, price_amount, archived_at, created_at, updated_at
		)
		VALUES ($1, $2, 'PUB-C', 1200, $3, $3, $3)`,
		archivedID, publishedProductID, now); err != nil {
		t.Fatalf("insert archived variant: %v", err)
	}

	draftProductID := uuid.New()
	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_products (id, slug, title, currency, created_at, updated_at)
		VALUES ($1, 'draft', 'Draft', 'RUB', $2, $2)`, draftProductID, now); err != nil {
		t.Fatalf("insert draft product: %v", err)
	}
	draftVariantID := uuid.New()
	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_product_variants (
			id, product_id, sku, price_amount, created_at, updated_at
		)
		VALUES ($1, $2, 'DRAFT-A', 1300, $3, $3)`,
		draftVariantID, draftProductID, now); err != nil {
		t.Fatalf("insert draft variant: %v", err)
	}

	coverAssetID := uuid.New()
	if _, err := migrationDB.ExecContext(ctx, `
		INSERT INTO catalog_product_images (product_id, asset_id, alt, position)
		VALUES ($1, $2, 'cover', 0), ($1, $3, 'other', 1)`,
		publishedProductID, coverAssetID, uuid.New()); err != nil {
		t.Fatalf("insert product images: %v", err)
	}

	missingID := uuid.New()
	variants, err := module.Variants(ctx, []uuid.UUID{
		availableID,
		unavailableID,
		archivedID,
		draftVariantID,
		missingID,
		availableID,
	})
	if err != nil {
		t.Fatalf("Variants: %v", err)
	}
	if len(variants) != 4 {
		t.Fatalf("variants = %d, want 4", len(variants))
	}

	byID := make(map[uuid.UUID]catalog.VariantSnapshot, len(variants))
	for _, variant := range variants {
		byID[variant.ID] = variant
	}

	available, ok := byID[availableID]
	if !ok {
		t.Fatal("available variant is missing")
	}
	if !available.Available {
		t.Fatal("available variant must be available")
	}
	if available.ProductSlug != "published" || available.ProductTitle != "Published" || available.Title != "Black" {
		t.Fatalf("available variant fields = %+v", available)
	}
	if available.PriceAmount != 1000 || available.CompareAtAmount == nil || *available.CompareAtAmount != 1200 {
		t.Fatalf("available variant price = %+v", available)
	}
	if available.Currency != "RUB" {
		t.Fatalf("available variant currency = %q", available.Currency)
	}
	if available.CoverAssetID == nil || *available.CoverAssetID != coverAssetID {
		t.Fatalf("available variant cover = %v", available.CoverAssetID)
	}

	if byID[unavailableID].Available {
		t.Fatal("unavailable variant must not be available")
	}
	if byID[archivedID].Available {
		t.Fatal("archived variant must not be available")
	}
	if byID[draftVariantID].Available {
		t.Fatal("draft product variant must not be available")
	}
	if _, ok := byID[missingID]; ok {
		t.Fatal("missing variant must not be returned")
	}
}
