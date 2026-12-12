package content

import (
	"context"
	"io/fs"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth"
)

type fakeAuthorizer struct{}

func (fakeAuthorizer) Can(context.Context, auth.Identity, string) (bool, error) {
	return true, nil
}

func (fakeAuthorizer) Require(string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func TestNewRequiresDependencies(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "missing database", mutate: func(cfg *Config) { cfg.DB = nil }},
		{name: "missing authorizer", mutate: func(cfg *Config) { cfg.Access = nil }},
		{name: "negative body limit", mutate: func(cfg *Config) { cfg.MaxBodyBytes = -1 }},
		{name: "negative content limit", mutate: func(cfg *Config) { cfg.MaxContentBytes = -1 }},
		{name: "content above body", mutate: func(cfg *Config) {
			cfg.MaxBodyBytes = 1024
			cfg.MaxContentBytes = 1024
		}},
		{name: "negative revisions", mutate: func(cfg *Config) { cfg.RevisionsPerEntry = -1 }},
		{name: "negative retention", mutate: func(cfg *Config) { cfg.ArchivedRetention = -time.Second }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := baseConfig(t)
			test.mutate(&cfg)
			if _, err := New(cfg); err == nil {
				t.Fatal("expected a configuration error")
			}
		})
	}
}

func TestNewBuildsHandler(t *testing.T) {
	module, err := New(baseConfig(t))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("Handler() must not be nil")
	}
}

func TestMigrationsContainsContentFiles(t *testing.T) {
	entries, err := fs.ReadDir(Migrations(), ".")
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			files = append(files, entry.Name())
		}
	}
	if len(files) != 3 {
		t.Fatalf("sql migrations = %d, want 3 (%v)", len(files), files)
	}
	for _, want := range []string{"05001_content_entries.sql", "05002_content_revisions.sql", "05003_content_published_refs_idx.sql"} {
		found := false
		for _, file := range files {
			if file == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("migration %q not found", want)
		}
	}
}

func TestPermissionConstants(t *testing.T) {
	want := map[string]string{
		PermissionPageRead:      "content.page.read",
		PermissionPageManage:    "content.page.manage",
		PermissionArticleRead:   "content.article.read",
		PermissionArticleManage: "content.article.manage",
	}
	for got, expected := range want {
		if got != expected {
			t.Fatalf("permission = %q, want %q", got, expected)
		}
	}
}

func baseConfig(t *testing.T) Config {
	t.Helper()
	return Config{
		DB:     lazyPool(t),
		Access: fakeAuthorizer{},
		Logger: logger.Nop(),
		Clock:  clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)),
		CSRF:   CSRFConfig{Disable: true},
	}
}

func lazyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://user:pass@127.0.0.1:1/db?sslmode=disable")
	if err != nil {
		t.Fatalf("create lazy pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
