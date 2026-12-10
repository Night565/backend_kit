package migrations_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/core/migrations"
)

func TestMigrationsLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start PostgreSQL with `make up` and export it")
	}

	db, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open sql: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	historyTable := fmt.Sprintf("kit_goose_%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+historyTable)
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS kit_migrations_test")
	})
	// Start from a clean target table even if a previous run crashed.
	if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS kit_migrations_test"); err != nil {
		t.Fatalf("reset target table: %v", err)
	}

	runner, err := migrations.New(db, os.DirFS("testdata/migrations"), migrations.Config{
		TableName: historyTable,
	}, logger.Nop())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	applied, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if len(applied) != 1 || applied[0].Version != 1 {
		t.Fatalf("applied = %+v", applied)
	}
	if !strings.Contains(applied[0].Path, "00001_create.sql") {
		t.Fatalf("path = %q", applied[0].Path)
	}

	// A second Up is a no-op.
	again, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("second Up: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("second Up applied %d migrations", len(again))
	}

	version, err := runner.Version(ctx)
	if err != nil || version != 1 {
		t.Fatalf("Version = %d, %v", version, err)
	}
	pending, err := runner.HasPending(ctx)
	if err != nil || pending {
		t.Fatalf("HasPending = %v, %v", pending, err)
	}

	statuses, err := runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(statuses) != 1 || !statuses[0].Applied {
		t.Fatalf("statuses = %+v", statuses)
	}

	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('kit_migrations_test') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatalf("check table: %v", err)
	}
	if !exists {
		t.Fatal("migration did not create the target table")
	}

	rolledBack, err := runner.Down(ctx)
	if err != nil {
		t.Fatalf("Down: %v", err)
	}
	if rolledBack == nil || rolledBack.Version != 1 {
		t.Fatalf("rolled back = %+v", rolledBack)
	}

	if err := db.QueryRowContext(ctx, "SELECT to_regclass('kit_migrations_test') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatalf("check table after down: %v", err)
	}
	if exists {
		t.Fatal("Down did not drop the target table")
	}
}
