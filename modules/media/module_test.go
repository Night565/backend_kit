package media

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
		{name: "missing storage", mutate: func(cfg *Config) { cfg.StorageDir = "" }},
		{name: "negative upload limit", mutate: func(cfg *Config) { cfg.MaxUploadBytes = -1 }},
		{name: "body below upload", mutate: func(cfg *Config) { cfg.MaxUploadBytes = 100; cfg.MaxBodyBytes = 10 }},
		{name: "negative pixels", mutate: func(cfg *Config) { cfg.MaxPixels = -1 }},
		{name: "negative concurrency", mutate: func(cfg *Config) { cfg.MaxConcurrent = -1 }},
		{name: "negative retention", mutate: func(cfg *Config) { cfg.Retention = -time.Second }},
		{name: "invalid base url", mutate: func(cfg *Config) { cfg.PublicBaseURL = "ftp://example.com" }},
		{name: "invalid variant", mutate: func(cfg *Config) { cfg.Variants = []VariantSpec{{Name: "Bad Name", LongEdge: 10}} }},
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

func TestMigrationsContainsMediaFiles(t *testing.T) {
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
	for _, want := range []string{"03001_media_assets.sql", "03002_media_variants.sql", "03003_media_blob_intents.sql"} {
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

func baseConfig(t *testing.T) Config {
	t.Helper()
	return Config{
		DB:         lazyPool(t),
		Access:     fakeAuthorizer{},
		Logger:     logger.Nop(),
		Clock:      clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)),
		StorageDir: t.TempDir(),
		CSRF:       CSRFConfig{Disable: true},
		RateLimit:  RateLimitConfig{Disable: true},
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
