package notifications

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

type fakeSender struct{}

func (fakeSender) Send(context.Context, Message) error { return nil }

func TestNewRequiresDependencies(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "missing database", mutate: func(cfg *Config) { cfg.DB = nil }},
		{name: "missing authorizer", mutate: func(cfg *Config) { cfg.Access = nil }},
		{name: "missing from", mutate: func(cfg *Config) { cfg.From = "" }},
		{name: "invalid from", mutate: func(cfg *Config) { cfg.From = "not-an-email" }},
		{name: "negative body limit", mutate: func(cfg *Config) { cfg.MaxBodyBytes = -1 }},
		{name: "negative retention", mutate: func(cfg *Config) { cfg.Retention = -time.Second }},
		{name: "negative attempts", mutate: func(cfg *Config) { cfg.Worker.MaxAttempts = -1 }},
		{name: "events without bus", mutate: func(cfg *Config) { cfg.Events = []string{"forms.submission.created"} }},
		{name: "empty event", mutate: func(cfg *Config) {
			cfg.Bus = nil
			cfg.Events = []string{" "}
		}},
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

func TestNewBuildsHandlerAndLifecycle(t *testing.T) {
	module, err := New(baseConfig(t))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("Handler() must not be nil")
	}
	if err := module.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := module.Start(context.Background()); err != nil {
		t.Fatalf("second Start() error = %v", err)
	}
	if err := module.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := module.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if err := module.Start(context.Background()); err == nil {
		t.Fatal("Start after Close must fail")
	}
}

func TestNewWithoutSenderRequiresSMTP(t *testing.T) {
	cfg := baseConfig(t)
	cfg.Sender = nil
	if _, err := New(cfg); err == nil {
		t.Fatal("expected an SMTP configuration error")
	}
}

func TestMigrationsContainsNotificationFiles(t *testing.T) {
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
	for _, want := range []string{
		"07001_notifications_templates.sql",
		"07002_notifications_rules.sql",
		"07003_notifications_deliveries.sql",
	} {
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
		DB:     lazyPool(t),
		Access: fakeAuthorizer{},
		Logger: logger.Nop(),
		Clock:  clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)),
		Sender: fakeSender{},
		From:   "no-reply@example.com",
		Worker: WorkerConfig{Disable: true},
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
