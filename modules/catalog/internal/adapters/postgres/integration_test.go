package postgres

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
	catalogmigrations "github.com/Night565/backend_kit/modules/catalog/migrations"
)

func TestStoreFlow(t *testing.T) {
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
		{Name: "catalog", FS: catalogmigrations.FS},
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

	store, err := NewStore(pool)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	root := newCategory("clothing", "Одежда", nil, now)
	child := newCategory("tshirts", "Футболки", &root.ID, now)
	if _, err := store.Categories().Insert(ctx, root); err != nil {
		t.Fatalf("insert root category: %v", err)
	}
	if _, err := store.Categories().Insert(ctx, child); err != nil {
		t.Fatalf("insert child category: %v", err)
	}

	depth, err := store.Categories().Depth(ctx, &root.ID)
	if err != nil {
		t.Fatalf("Depth() error = %v", err)
	}
	if depth != 1 {
		t.Fatalf("root depth = %d, want 1", depth)
	}
	descendant, err := store.Categories().IsDescendant(ctx, root.ID, child.ID)
	if err != nil {
		t.Fatalf("IsDescendant() error = %v", err)
	}
	if !descendant {
		t.Fatal("child must be a descendant of root")
	}
	exists, err := store.Categories().ExistsAll(ctx, []uuid.UUID{root.ID, child.ID})
	if err != nil {
		t.Fatalf("ExistsAll() error = %v", err)
	}
	if !exists {
		t.Fatal("categories must exist")
	}

	tree, err := store.Categories().PublicTree(ctx)
	if err != nil {
		t.Fatalf("PublicTree() error = %v", err)
	}
	if len(tree) != 1 || len(tree[0].Children) != 1 || tree[0].Children[0].Category.Slug != "tshirts" {
		t.Fatalf("tree = %+v", tree)
	}
	public, err := store.Categories().GetPublic(ctx, "clothing")
	if err != nil {
		t.Fatalf("GetPublic() error = %v", err)
	}
	if len(public.Breadcrumbs) != 1 || len(public.Children) != 1 {
		t.Fatalf("public category = %+v", public)
	}

	product := newProduct("tshirt", "Футболка", []uuid.UUID{child.ID}, now)
	product.PriceFromAmount, product.PriceToAmount = product.PriceRange()
	created, err := store.Products().Insert(ctx, product)
	if err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if created.Slug != product.Slug || len(created.Variants) != 2 || len(created.Categories) != 1 {
		t.Fatalf("created product = %+v", created)
	}
	if created.PriceFromAmount == nil || *created.PriceFromAmount != 1000 {
		t.Fatalf("price from = %v", created.PriceFromAmount)
	}

	if _, err := store.Products().GetPublished(ctx, product.Slug, now); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("GetPublished() before publish error = %v, want ErrNotFound", err)
	}

	published, err := store.Products().MarkPublished(ctx, product.ID, 1, now, now)
	if err != nil {
		t.Fatalf("MarkPublished() error = %v", err)
	}
	if published.Status != domain.StatusPublished || published.Version != 2 {
		t.Fatalf("published = %+v", published)
	}

	publicProduct, err := store.Products().GetPublished(ctx, product.Slug, now)
	if err != nil {
		t.Fatalf("GetPublished() error = %v", err)
	}
	if publicProduct.Slug != product.Slug || len(publicProduct.Variants) != 2 {
		t.Fatalf("published product = %+v", publicProduct)
	}

	list, err := store.Products().List(ctx, ports.ProductListFilter{
		Public:       true,
		CategorySlug: "clothing",
		Query:        "tshirt",
		Sort:         domain.ProductSortNew,
		Now:          now,
		Limit:        10,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 1 || list[0].Slug != "tshirt" || !list[0].Available {
		t.Fatalf("list = %+v", list)
	}

	minPrice := int64(900)
	maxPrice := int64(1100)
	list, err = store.Products().List(ctx, ports.ProductListFilter{
		Public:   true,
		MinPrice: &minPrice,
		MaxPrice: &maxPrice,
		Sort:     domain.ProductSortPriceAsc,
		Now:      now,
		Limit:    10,
	})
	if err != nil {
		t.Fatalf("List() by price error = %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("price list = %+v", list)
	}

	refs, err := store.SitemapRefs(ctx, ports.SitemapRefFilter{Now: now, Limit: 10})
	if err != nil {
		t.Fatalf("SitemapRefs() error = %v", err)
	}
	if len(refs) != 3 {
		t.Fatalf("sitemap refs = %+v", refs)
	}

	draft, err := store.Products().ClearPublication(ctx, product.ID, 2, domain.StatusDraft, now)
	if err != nil {
		t.Fatalf("ClearPublication() error = %v", err)
	}
	if draft.Status != domain.StatusDraft || draft.PublishedAt != nil {
		t.Fatalf("draft = %+v", draft)
	}

	adminList, err := store.Products().List(ctx, ports.ProductListFilter{
		Sort:  domain.ProductSortNew,
		Now:   now,
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("admin List() without status error = %v", err)
	}
	if len(adminList) != 1 || adminList[0].Slug != "tshirt" || adminList[0].Status != domain.StatusDraft {
		t.Fatalf("admin list without status = %+v", adminList)
	}

	archived, err := store.Products().ClearPublication(ctx, product.ID, draft.Version, domain.StatusArchived, now)
	if err != nil {
		t.Fatalf("archive product error = %v", err)
	}
	if archived.Status != domain.StatusArchived || archived.ArchivedAt == nil {
		t.Fatalf("archived = %+v", archived)
	}
	unarchived, err := store.Products().Unarchive(ctx, product.ID, archived.Version, now)
	if err != nil {
		t.Fatalf("Unarchive() error = %v", err)
	}
	if unarchived.Status != domain.StatusDraft || unarchived.ArchivedAt != nil {
		t.Fatalf("unarchived = %+v", unarchived)
	}

	archivedCategory, err := store.Categories().Archive(ctx, child.ID, 1, now)
	if err != nil {
		t.Fatalf("archive category error = %v", err)
	}
	if archivedCategory.Status != domain.CategoryStatusArchived {
		t.Fatalf("archived category = %+v", archivedCategory)
	}
	unarchivedCategory, err := store.Categories().Unarchive(ctx, child.ID, archivedCategory.Version, now)
	if err != nil {
		t.Fatalf("unarchive category error = %v", err)
	}
	if unarchivedCategory.Status != domain.CategoryStatusHidden {
		t.Fatalf("unarchived category = %+v", unarchivedCategory)
	}
}

func newCategory(slug, title string, parentID *uuid.UUID, now time.Time) domain.Category {
	return domain.Category{
		ID:        uuid.New(),
		ParentID:  parentID,
		Slug:      slug,
		Title:     title,
		Status:    domain.CategoryStatusActive,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func newProduct(slug, title string, categoryIDs []uuid.UUID, now time.Time) domain.Product {
	productID := uuid.New()
	return domain.Product{
		ID:               productID,
		Slug:             slug,
		Title:            title,
		ShortDescription: "Short",
		Description:      "Description",
		Status:           domain.StatusDraft,
		Currency:         "RUB",
		Attributes:       map[string]any{"material": "хлопок"},
		Options: []domain.ProductOption{
			{Key: "color", Values: []string{"black", "white"}},
		},
		Images:      []domain.Image{{AssetID: uuid.New(), Alt: "Cover"}},
		CategoryIDs: categoryIDs,
		Variants: []domain.Variant{
			{
				ID:           uuid.New(),
				ProductID:    productID,
				SKU:          "TSHIRT-BLK",
				OptionValues: map[string]string{"color": "black"},
				PriceAmount:  1000,
				Available:    true,
				CreatedAt:    now,
				UpdatedAt:    now,
			},
			{
				ID:           uuid.New(),
				ProductID:    productID,
				SKU:          "TSHIRT-WHT",
				OptionValues: map[string]string{"color": "white"},
				PriceAmount:  1200,
				Available:    true,
				CreatedAt:    now,
				UpdatedAt:    now,
			},
		},
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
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
