package database_test

import (
	"context"
	stderrors "errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
)

func openTestPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start PostgreSQL with `make up` and export it")
	}

	ctx := context.Background()
	pool, err := database.Open(ctx, database.Config{
		DSN:            dsn,
		MaxConns:       4,
		ConnectTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

func uniqueTable(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

func dropTable(t *testing.T, pool *pgxpool.Pool, table string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "DROP TABLE IF EXISTS "+table); err != nil {
		t.Logf("cleanup %s: %v", table, err)
	}
}

func TestInTxCommits(t *testing.T) {
	pool, ctx := openTestPool(t)
	table := uniqueTable("kit_commit")
	t.Cleanup(func() { dropTable(t, pool, table) })

	manager := database.NewTxManager(pool)
	err := manager.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "CREATE TABLE "+table+" (id integer PRIMARY KEY, email text UNIQUE)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO "+table+" (id, email) VALUES ($1, $2)", 1, "user@example.com")
		return err
	})
	if err != nil {
		t.Fatalf("InTx: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}

	_, err = pool.Exec(ctx, "INSERT INTO "+table+" (id, email) VALUES ($1, $2)", 2, "user@example.com")
	if !database.IsUniqueViolation(err) {
		t.Fatalf("expected a unique violation, got %v", err)
	}
}

func TestInTxRollsBackOnError(t *testing.T) {
	pool, ctx := openTestPool(t)
	table := uniqueTable("kit_rollback")
	t.Cleanup(func() { dropTable(t, pool, table) })

	manager := database.NewTxManager(pool)
	sentinel := stderrors.New("application failure")

	err := manager.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "CREATE TABLE "+table+" (id integer)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO "+table+" (id) VALUES ($1)", 1); err != nil {
			return err
		}
		return sentinel
	})
	if !stderrors.Is(err, sentinel) {
		t.Fatalf("InTx error = %v, want sentinel", err)
	}

	var relations int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM pg_class WHERE relname = $1 AND relkind = 'r'", table,
	).Scan(&relations); err != nil {
		t.Fatalf("check relation: %v", err)
	}
	if relations != 0 {
		t.Fatalf("table %s survived rollback", table)
	}
}

func TestIsNotFound(t *testing.T) {
	pool, ctx := openTestPool(t)
	table := uniqueTable("kit_notfound")
	t.Cleanup(func() { dropTable(t, pool, table) })

	manager := database.NewTxManager(pool)
	err := manager.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "CREATE TABLE "+table+" (id integer PRIMARY KEY)"); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("prepare table: %v", err)
	}

	var id int
	err = pool.QueryRow(ctx, "SELECT id FROM "+table+" WHERE id = $1", 42).Scan(&id)
	if !database.IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
	if database.IsUniqueViolation(err) {
		t.Fatal("not-found error classified as unique violation")
	}
}

func TestStatementTimeoutApplied(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	pool, err := database.Open(ctx, database.Config{
		DSN:              dsn,
		MaxConns:         1,
		ConnectTimeout:   5 * time.Second,
		StatementTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)

	var value string
	if err := pool.QueryRow(ctx, "SHOW statement_timeout").Scan(&value); err != nil {
		t.Fatalf("show statement_timeout: %v", err)
	}
	if value != "2s" {
		t.Fatalf("statement_timeout = %q", value)
	}
}
