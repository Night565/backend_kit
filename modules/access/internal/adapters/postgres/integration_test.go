package postgres_test

import (
	"context"
	stderrors "errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/access/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/access/internal/application/ports"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
	accessmigrations "github.com/Night565/backend_kit/modules/access/migrations"
)

var (
	testPool  *pgxpool.Pool
	testStore *postgres.Store
)

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		os.Exit(m.Run())
	}
	os.Exit(runTests(m, dsn))
}

func runTests(m *testing.M, dsn string) int {
	ctx := context.Background()

	admin, err := database.OpenSQL(dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: open admin database: %v\n", err)
		return 1
	}
	defer func() { _ = admin.Close() }()

	schema := "access_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: create schema: %v\n", err)
		return 1
	}
	defer func() {
		_, _ = admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: build dsn: %v\n", err)
		return 1
	}

	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: open migration database: %v\n", err)
		return 1
	}
	defer func() { _ = migrationDB.Close() }()

	runner, err := kitmigrations.New(migrationDB, accessmigrations.FS, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: create migration runner: %v\n", err)
		return 1
	}
	if _, err := runner.Up(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: apply migrations: %v\n", err)
		return 1
	}

	pool, err := database.Open(ctx, database.Config{DSN: testDSN})
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: open pool: %v\n", err)
		return 1
	}
	defer pool.Close()

	store, err := postgres.NewStore(pool)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: create store: %v\n", err)
		return 1
	}

	testPool = pool
	testStore = store
	return m.Run()
}

func TestSeededUserRole(t *testing.T) {
	reset(t)

	info, permissions, err := testStore.Permissions().RolePermissions(context.Background(), domain.RoleUser)
	if err != nil {
		t.Fatalf("RolePermissions() error = %v", err)
	}
	if info.Name != domain.RoleUser || info.Version != 1 {
		t.Fatalf("role = %+v", info)
	}
	if len(permissions) != 0 {
		t.Fatalf("permissions = %v, want empty", permissions)
	}
}

func TestReplaceAndBumpVersion(t *testing.T) {
	reset(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	err := testStore.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		info, err := store.Permissions().LockRole(ctx, domain.RoleUser)
		if err != nil {
			return err
		}
		if info.Version != 1 {
			t.Fatalf("locked version = %d, want 1", info.Version)
		}
		if err := store.Permissions().Replace(ctx, domain.RoleUser, []domain.Permission{
			"media.asset.upload",
			"content.article.read",
		}); err != nil {
			return err
		}
		version, err := store.Permissions().BumpVersion(ctx, domain.RoleUser, now)
		if err != nil {
			return err
		}
		if version != 2 {
			t.Fatalf("version = %d, want 2", version)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("InTx() error = %v", err)
	}

	info, permissions, err := testStore.Permissions().RolePermissions(ctx, domain.RoleUser)
	if err != nil {
		t.Fatalf("RolePermissions() error = %v", err)
	}
	if info.Version != 2 || !info.UpdatedAt.Equal(now) {
		t.Fatalf("role = %+v", info)
	}
	if len(permissions) != 2 || permissions[0] != "content.article.read" || permissions[1] != "media.asset.upload" {
		t.Fatalf("permissions = %v", permissions)
	}
}

func TestPermissionConstraints(t *testing.T) {
	reset(t)
	ctx := context.Background()

	if _, err := testPool.Exec(ctx, `
		INSERT INTO access_role_permissions (role, permission)
		VALUES ('user', 'admin')`); !database.IsCheckViolation(err) {
		t.Fatalf("invalid permission error = %v, want check violation", err)
	}

	if _, err := testPool.Exec(ctx, `
		INSERT INTO access_role_permissions (role, permission)
		VALUES ('user', 'content.article.read')`); err != nil {
		t.Fatalf("insert permission: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO access_role_permissions (role, permission)
		VALUES ('user', 'content.article.read')`); !database.IsUniqueViolation(err) {
		t.Fatalf("duplicate error = %v, want unique violation", err)
	}
}

func TestRoleDeleteCascadesPermissions(t *testing.T) {
	reset(t)
	ctx := context.Background()

	if _, err := testPool.Exec(ctx, `
		INSERT INTO access_role_permissions (role, permission)
		VALUES ('user', 'content.article.read')`); err != nil {
		t.Fatalf("insert permission: %v", err)
	}
	if _, err := testPool.Exec(ctx, `DELETE FROM access_roles WHERE name = 'user'`); err != nil {
		t.Fatalf("delete role: %v", err)
	}

	_, _, err := testStore.Permissions().RolePermissions(ctx, domain.RoleUser)
	if !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("RolePermissions() error = %v, want not found", err)
	}

	var count int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM access_role_permissions`).Scan(&count); err != nil {
		t.Fatalf("count permissions: %v", err)
	}
	if count != 0 {
		t.Fatalf("permissions after cascade = %d, want 0", count)
	}
}

func reset(t *testing.T) {
	t.Helper()
	if testStore == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	if _, err := testPool.Exec(ctx, `TRUNCATE access_role_permissions, access_roles`); err != nil {
		t.Fatalf("truncate access tables: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO access_roles (name, version, created_at, updated_at)
		VALUES ('user', 1, now(), now())`); err != nil {
		t.Fatalf("seed access role: %v", err)
	}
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
