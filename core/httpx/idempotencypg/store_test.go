package idempotencypg_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/httpx/idempotencypg"
)

type fakeDB struct{}

func (fakeDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (fakeDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (fakeDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func TestNewValidation(t *testing.T) {
	if _, err := idempotencypg.New(nil, idempotencypg.Config{}); err == nil {
		t.Fatal("expected an error for a nil database")
	}

	invalid := []string{"1abc", "bad;drop", "a.b.c", strings.Repeat("a", 70), "with space"}
	for _, table := range invalid {
		if _, err := idempotencypg.New(fakeDB{}, idempotencypg.Config{Table: table}); err == nil {
			t.Errorf("expected an error for table %q", table)
		}
	}

	valid := []string{"", "http_idempotency", "public.http_idempotency", "idem_2026"}
	for _, table := range valid {
		if _, err := idempotencypg.New(fakeDB{}, idempotencypg.Config{Table: table}); err != nil {
			t.Errorf("unexpected error for table %q: %v", table, err)
		}
	}
}

func offlinePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, err := database.Open(context.Background(), database.Config{
		DSN:            dsn,
		MaxConns:       4,
		ConnectTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newTestStore(t *testing.T) (*idempotencypg.Store, *pgxpool.Pool) {
	t.Helper()
	pool := offlinePool(t)
	table := fmt.Sprintf("http_idem_%d", time.Now().UnixNano())

	ctx := context.Background()
	ddl := fmt.Sprintf(`CREATE TABLE %s (
		key text PRIMARY KEY,
		fingerprint text NOT NULL,
		attempt text NOT NULL DEFAULT '',
		in_progress boolean NOT NULL,
		status integer,
		header jsonb,
		body bytea,
		created_at timestamptz NOT NULL DEFAULT now(),
		expires_at timestamptz NOT NULL
	)`, table)
	if _, err := pool.Exec(ctx, ddl); err != nil {
		t.Fatalf("create table: %v", err)
	}
	index := fmt.Sprintf("CREATE INDEX %s_expires_idx ON %s (expires_at)", table, table)
	if _, err := pool.Exec(ctx, index); err != nil {
		t.Fatalf("create index: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP TABLE IF EXISTS "+table)
	})

	store, err := idempotencypg.New(pool, idempotencypg.Config{Table: table})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return store, pool
}

func TestStoreLifecycle(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	record, created, err := store.Begin(ctx, "key-1", "fp-1", time.Minute)
	if err != nil || !created {
		t.Fatalf("Begin = %v, %v", created, err)
	}
	if record.Fingerprint != "fp-1" || !record.InProgress {
		t.Fatalf("record = %+v", record)
	}

	record, created, err = store.Begin(ctx, "key-1", "fp-1", time.Minute)
	if err != nil || created {
		t.Fatalf("second Begin = %v, %v", created, err)
	}
	if !record.InProgress {
		t.Fatalf("record is not in progress: %+v", record)
	}

	if err := store.Complete(ctx, "key-1", httpx.IdempotencyRecord{
		Fingerprint: "fp-1",
		Attempt:     record.Attempt,
		Status:      201,
		Header:      map[string][]string{"Content-Type": {"application/json"}},
		Body:        []byte(`{"ok":true}`),
	}, time.Minute); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	record, created, err = store.Begin(ctx, "key-1", "fp-1", time.Minute)
	if err != nil || created {
		t.Fatalf("third Begin = %v, %v", created, err)
	}
	if record.InProgress || record.Status != 201 {
		t.Fatalf("record = %+v", record)
	}
	if string(record.Body) != `{"ok":true}` {
		t.Fatalf("body = %s", record.Body)
	}
	if values := record.Header["Content-Type"]; len(values) != 1 || values[0] != "application/json" {
		t.Fatalf("header = %v", record.Header)
	}
}

func TestStoreFingerprintMismatch(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	if _, created, err := store.Begin(ctx, "key-1", "fp-1", time.Minute); err != nil || !created {
		t.Fatalf("Begin = %v, %v", created, err)
	}

	record, created, err := store.Begin(ctx, "key-1", "fp-2", time.Minute)
	if err != nil || created {
		t.Fatalf("Begin = %v, %v", created, err)
	}
	if record.Fingerprint != "fp-1" {
		t.Fatalf("fingerprint = %q", record.Fingerprint)
	}
}

func TestStoreAbortReleasesKey(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	record, created, err := store.Begin(ctx, "key-1", "fp-1", time.Minute)
	if err != nil || !created {
		t.Fatalf("Begin = %v, %v", created, err)
	}
	if err := store.Abort(ctx, "key-1", record.Attempt); err != nil {
		t.Fatalf("Abort: %v", err)
	}

	_, created, err = store.Begin(ctx, "key-1", "fp-1", time.Minute)
	if err != nil || !created {
		t.Fatalf("Begin after abort = %v, %v", created, err)
	}
}

func TestStoreReplacesExpiredRecord(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	if _, created, err := store.Begin(ctx, "key-1", "fp-1", -time.Second); err != nil || !created {
		t.Fatalf("Begin = %v, %v", created, err)
	}

	record, created, err := store.Begin(ctx, "key-1", "fp-2", time.Minute)
	if err != nil || !created {
		t.Fatalf("Begin after expiry = %v, %v", created, err)
	}
	if record.Fingerprint != "fp-2" || !record.InProgress {
		t.Fatalf("record = %+v", record)
	}
}

func TestStoreConcurrentBegin(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	var createdCount atomic.Int64
	var wg sync.WaitGroup
	errs := make(chan error, 10)

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, created, err := store.Begin(ctx, "key-1", "fp-1", time.Minute)
			if err != nil {
				errs <- err
				return
			}
			if created {
				createdCount.Add(1)
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("Begin: %v", err)
	}
	if createdCount.Load() != 1 {
		t.Fatalf("created count = %d", createdCount.Load())
	}
}

func TestStoreDeleteExpired(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		key := fmt.Sprintf("expired-%d", i)
		if _, created, err := store.Begin(ctx, key, "fp", -time.Second); err != nil || !created {
			t.Fatalf("Begin = %v, %v", created, err)
		}
	}

	deleted, err := store.DeleteExpired(ctx, 10)
	if err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if deleted != 3 {
		t.Fatalf("deleted = %d", deleted)
	}
}

func TestStorePurgeExpiredAcrossBatches(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		key := fmt.Sprintf("expired-%d", i)
		if _, created, err := store.Begin(ctx, key, "fp", -time.Second); err != nil || !created {
			t.Fatalf("Begin = %v, %v", created, err)
		}
	}
	if _, created, err := store.Begin(ctx, "active", "fp", time.Hour); err != nil || !created {
		t.Fatalf("Begin active = %v, %v", created, err)
	}

	total, err := store.PurgeExpired(ctx, 2)
	if err != nil {
		t.Fatalf("PurgeExpired: %v", err)
	}
	if total != 5 {
		t.Fatalf("purged = %d", total)
	}

	if _, created, err := store.Begin(ctx, "active", "fp", time.Hour); err != nil || created {
		t.Fatalf("active record was purged: created=%v err=%v", created, err)
	}
}
