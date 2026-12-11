package migrations

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
)

func TestMigrationsUpDown(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	admin, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	defer func() { _ = admin.Close() }()

	schema := "auth_mig_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}

	db, err := database.OpenSQL(testDSN)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	defer func() { _ = db.Close() }()

	runner, err := kitmigrations.New(db, FS, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		t.Fatalf("create migration runner: %v", err)
	}

	applied, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("Up() error = %v", err)
	}
	if len(applied) != 3 {
		t.Fatalf("applied migrations = %d, want 3", len(applied))
	}
	if got := countAuthTables(t, ctx, db, schema); got != 3 {
		t.Fatalf("auth tables = %d, want 3", got)
	}

	for i := 0; i < 3; i++ {
		rolledBack, err := runner.Down(ctx)
		if err != nil {
			t.Fatalf("Down() error = %v", err)
		}
		if rolledBack == nil {
			t.Fatal("Down() must roll back a migration")
		}
	}
	if got := countAuthTables(t, ctx, db, schema); got != 0 {
		t.Fatalf("auth tables after down = %d, want 0", got)
	}
}

func countAuthTables(t *testing.T, ctx context.Context, db *sql.DB, schema string) int {
	t.Helper()

	var count int
	err := db.QueryRowContext(ctx, `
		SELECT count(*)
		FROM information_schema.tables
		WHERE table_schema = $1 AND table_name IN ('auth_users', 'auth_sessions', 'auth_password_resets')`, schema).Scan(&count)
	if err != nil {
		t.Fatalf("count auth tables: %v", err)
	}
	return count
}

func dsnWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}
