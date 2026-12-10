package migrations_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/core/migrations"
)

func offlineDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.OpenSQL("postgres://user:pass@127.0.0.1:1/offline")
	if err != nil {
		t.Fatalf("open sql: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestNewValidation(t *testing.T) {
	if _, err := migrations.New(nil, os.DirFS("."), migrations.Config{}, logger.Nop()); err == nil {
		t.Fatal("expected an error for a nil database")
	}
	if _, err := migrations.New(offlineDB(t), nil, migrations.Config{}, logger.Nop()); err == nil {
		t.Fatal("expected an error for a nil filesystem")
	}
	if _, err := migrations.New(offlineDB(t), os.DirFS("testdata/migrations"), migrations.Config{TableName: "bad name; drop"}, logger.Nop()); err == nil {
		t.Fatal("expected an error for an unsafe table name")
	}
}

func TestRunnerWithoutMigrationsIsNoop(t *testing.T) {
	runner, err := migrations.New(offlineDB(t), os.DirFS(t.TempDir()), migrations.Config{}, logger.Nop())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx := context.Background()
	applied, err := runner.Up(ctx)
	if err != nil || applied != nil {
		t.Fatalf("Up = %v, %v", applied, err)
	}
	statuses, err := runner.Status(ctx)
	if err != nil || statuses != nil {
		t.Fatalf("Status = %v, %v", statuses, err)
	}
	version, err := runner.Version(ctx)
	if err != nil || version != 0 {
		t.Fatalf("Version = %v, %v", version, err)
	}
	pending, err := runner.HasPending(ctx)
	if err != nil || pending {
		t.Fatalf("HasPending = %v, %v", pending, err)
	}
}

func TestNewAcceptsEmbeddedFS(t *testing.T) {
	if _, err := migrations.New(offlineDB(t), os.DirFS("testdata/migrations"), migrations.Config{}, logger.Nop()); err != nil {
		t.Fatalf("New: %v", err)
	}
}

func TestNewMultiAcceptsSources(t *testing.T) {
	sources := []migrations.Source{
		{
			Name: "app",
			FS: fstest.MapFS{
				"00001_init.sql": &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\n")},
			},
		},
		{
			Name: "plugin",
			FS: fstest.MapFS{
				"01000_plugin.sql": &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\n")},
			},
		},
	}

	if _, err := migrations.NewMulti(offlineDB(t), sources, migrations.Config{}, logger.Nop()); err != nil {
		t.Fatalf("NewMulti: %v", err)
	}
}

func TestNewMultiRejectsDuplicateVersions(t *testing.T) {
	sources := []migrations.Source{
		{Name: "app", FS: fstest.MapFS{"00001_init.sql": &fstest.MapFile{Data: []byte("-- +goose Up\n")}}},
		{Name: "plugin", FS: fstest.MapFS{"00001_plugin.sql": &fstest.MapFile{Data: []byte("-- +goose Up\n")}}},
	}

	if _, err := migrations.NewMulti(offlineDB(t), sources, migrations.Config{}, logger.Nop()); err == nil {
		t.Fatal("expected a duplicate version error")
	}
}

func TestNewRejectsNegativeLockTimeout(t *testing.T) {
	if _, err := migrations.New(offlineDB(t), os.DirFS("testdata/migrations"), migrations.Config{LockTimeout: -time.Second}, logger.Nop()); err == nil {
		t.Fatal("expected an error")
	}
}
