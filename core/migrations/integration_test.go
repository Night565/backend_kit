package migrations_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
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

func TestMigrationsAllowOutOfOrder(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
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
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS kit_order_test")
	})
	_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS kit_order_test")

	initial := fstest.MapFS{
		"00001_init.sql":  &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\n")},
		"00003_later.sql": &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\n")},
	}
	runner, err := migrations.NewMulti(db, []migrations.Source{
		{Name: "app", FS: initial},
	}, migrations.Config{TableName: historyTable}, logger.Nop())
	if err != nil {
		t.Fatalf("NewMulti: %v", err)
	}
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("initial Up: %v", err)
	}

	withMissing := fstest.MapFS{
		"00001_init.sql":   &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\n")},
		"00002_middle.sql": &fstest.MapFile{Data: []byte("-- +goose Up\nCREATE TABLE kit_order_test (id int);\n-- +goose Down\nDROP TABLE kit_order_test;\n")},
		"00003_later.sql":  &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\n")},
	}
	runner, err = migrations.NewMulti(db, []migrations.Source{
		{Name: "app", FS: withMissing},
	}, migrations.Config{TableName: historyTable}, logger.Nop())
	if err != nil {
		t.Fatalf("NewMulti with missing: %v", err)
	}
	applied, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("out-of-order Up: %v", err)
	}
	if len(applied) != 1 || applied[0].Version != 2 {
		t.Fatalf("applied = %+v", applied)
	}
}

func TestMigrationsMultiSource(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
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
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS kit_app_test")
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS kit_plugin_test")
	})
	_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS kit_app_test")
	_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS kit_plugin_test")

	runner, err := migrations.NewMulti(db, []migrations.Source{
		{Name: "app", FS: os.DirFS("testdata/app")},
		{Name: "plugin", FS: os.DirFS("testdata/plugin")},
	}, migrations.Config{TableName: historyTable}, logger.Nop())
	if err != nil {
		t.Fatalf("NewMulti: %v", err)
	}

	applied, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if len(applied) != 2 {
		t.Fatalf("applied = %d", len(applied))
	}
	if applied[0].Version != 1 || applied[1].Version != 1000 {
		t.Fatalf("versions = %d, %d", applied[0].Version, applied[1].Version)
	}

	for _, table := range []string{"kit_app_test", "kit_plugin_test"} {
		var exists bool
		if err := db.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
			t.Fatalf("check %s: %v", table, err)
		}
		if !exists {
			t.Fatalf("table %s was not created", table)
		}
	}

	statuses, err := runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(statuses) != 2 {
		t.Fatalf("statuses = %d", len(statuses))
	}

	rolledBack, err := runner.Down(ctx)
	if err != nil {
		t.Fatalf("Down: %v", err)
	}
	if rolledBack == nil || rolledBack.Version != 1000 {
		t.Fatalf("rolled back = %+v", rolledBack)
	}

	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('kit_plugin_test') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatalf("check plugin table: %v", err)
	}
	if exists {
		t.Fatal("Down did not roll back the plugin migration")
	}
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('kit_app_test') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatalf("check app table: %v", err)
	}
	if !exists {
		t.Fatal("Down rolled back the app migration")
	}
}

func TestMigrationsLockPreventsConcurrentApply(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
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
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS kit_lock_test")
	})
	_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS kit_lock_test")

	newRunner := func() *migrations.Runner {
		runner, err := migrations.New(db, os.DirFS("testdata/lock"), migrations.Config{
			TableName:     historyTable,
			LockTimeout:   5 * time.Second,
			UnlockTimeout: 5 * time.Second,
		}, logger.Nop())
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		return runner
	}

	first := newRunner()
	second := newRunner()

	var (
		wg      sync.WaitGroup
		results [2][]migrations.Applied
		errs    [2]error
		start   = make(chan struct{})
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		results[0], errs[0] = first.Up(ctx)
	}()
	go func() {
		defer wg.Done()
		<-start
		results[1], errs[1] = second.Up(ctx)
	}()
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("runner %d: %v", i, err)
		}
	}
	if total := len(results[0]) + len(results[1]); total != 1 {
		t.Fatalf("applied total = %d", total)
	}

	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('kit_lock_test') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatalf("check table: %v", err)
	}
	if !exists {
		t.Fatal("migration did not create the table")
	}
}
