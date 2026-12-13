package postgres

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

func TestProductListQueryPlanUsesIndex(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	pool := benchmarkStore(t, ctx, dsn)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire connection: %v", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SET enable_seqscan = off"); err != nil {
		t.Fatalf("disable seqscan: %v", err)
	}

	repository := &productRepository{db: conn}
	filter := ports.ProductListFilter{
		Public: true,
		Sort:   domain.ProductSortNew,
		Now:    time.Now().UTC(),
		Limit:  50,
	}
	query, args, err := repository.buildListQuery(ctx, filter)
	if err != nil {
		t.Fatalf("buildListQuery: %v", err)
	}

	var plan []byte
	if err := conn.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+query, args...).Scan(&plan); err != nil {
		t.Fatalf("explain: %v", err)
	}
	if !bytes.Contains(plan, []byte("Index Scan")) && !bytes.Contains(plan, []byte("Bitmap Heap Scan")) {
		t.Fatalf("plan does not use a product index: %s", plan)
	}
}
