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
	"github.com/Night565/backend_kit/modules/seo/internal/application/ports"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
	seomigrations "github.com/Night565/backend_kit/modules/seo/migrations"
)

func TestStoreRedirectFlow(t *testing.T) {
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

	schema := "seo_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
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
		{Name: "seo", FS: seomigrations.FS},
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
		t.Fatalf("NewStore: %v", err)
	}
	repository := store.Redirects()

	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	actor := uuid.New()
	exact := domain.Redirect{
		ID:         uuid.New(),
		FromPath:   "/old",
		ToPath:     "/new",
		MatchType:  domain.MatchTypeExact,
		StatusCode: 301,
		Enabled:    true,
		Version:    1,
		CreatedBy:  &actor,
		UpdatedBy:  &actor,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := repository.Insert(ctx, exact); err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if err := repository.Insert(ctx, exact); !errors.Is(err, ports.ErrRedirectTaken) {
		t.Fatalf("duplicate Insert error = %v", err)
	}

	loaded, err := repository.Get(ctx, exact.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if loaded.FromPath != exact.FromPath || loaded.MatchType != domain.MatchTypeExact || !loaded.Enabled {
		t.Fatalf("loaded = %+v", loaded)
	}

	prefix := domain.Redirect{
		ID:         uuid.New(),
		FromPath:   "/legacy/",
		ToPath:     "/modern/",
		MatchType:  domain.MatchTypePrefix,
		StatusCode: 308,
		Enabled:    true,
		Version:    1,
		CreatedAt:  now.Add(time.Second),
		UpdatedAt:  now.Add(time.Second),
	}
	if err := repository.Insert(ctx, prefix); err != nil {
		t.Fatalf("Insert prefix: %v", err)
	}

	resolved, err := repository.Resolve(ctx, domain.MatchCandidates("/old"))
	if err != nil {
		t.Fatalf("Resolve exact: %v", err)
	}
	if resolved.ID != exact.ID {
		t.Fatalf("resolved exact = %+v", resolved)
	}

	resolved, err = repository.Resolve(ctx, domain.MatchCandidates("/legacy/a/b"))
	if err != nil {
		t.Fatalf("Resolve prefix: %v", err)
	}
	if resolved.ID != prefix.ID {
		t.Fatalf("resolved prefix = %+v", resolved)
	}

	if _, err := repository.Update(ctx, domain.Redirect{
		ID:         exact.ID,
		FromPath:   "/old",
		ToPath:     "/newer",
		MatchType:  domain.MatchTypeExact,
		StatusCode: 302,
		Enabled:    true,
		UpdatedBy:  &actor,
		UpdatedAt:  now.Add(time.Minute),
	}, 1); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, err := repository.Update(ctx, domain.Redirect{
		ID:         exact.ID,
		FromPath:   "/old",
		ToPath:     "/other",
		MatchType:  domain.MatchTypeExact,
		StatusCode: 301,
		Enabled:    true,
		UpdatedAt:  now.Add(2 * time.Minute),
	}, 1); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale Update error = %v", err)
	}

	list, err := repository.List(ctx, ports.RedirectListFilter{Limit: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("list = %+v", list)
	}

	if err := repository.Delete(ctx, exact.ID, 2); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repository.Get(ctx, exact.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Get deleted error = %v", err)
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
