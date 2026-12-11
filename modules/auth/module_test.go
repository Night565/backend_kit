package auth

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
)

func TestNewRequiresDatabase(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("expected error for missing database")
	}
}

func TestNewValidatesConfig(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "invalid registration", mutate: func(cfg *Config) { cfg.Registration = RegistrationMode("invite") }},
		{name: "negative session TTL", mutate: func(cfg *Config) { cfg.SessionTTL = -time.Second }},
		{name: "negative idle TTL", mutate: func(cfg *Config) { cfg.IdleTTL = -time.Second }},
		{name: "low bcrypt cost", mutate: func(cfg *Config) { cfg.BcryptCost = 9 }},
		{name: "high bcrypt cost", mutate: func(cfg *Config) { cfg.BcryptCost = 15 }},
		{name: "negative body limit", mutate: func(cfg *Config) { cfg.MaxBodyBytes = -1 }},
		{name: "invalid cookie name", mutate: func(cfg *Config) { cfg.Cookie.Name = "bad name" }},
		{name: "negative rate limit", mutate: func(cfg *Config) {
			cfg.RateLimit = RateLimitConfig{Login: RateLimitRule{PerMinute: -1}}
		}},
		{name: "negative csrf max age", mutate: func(cfg *Config) {
			cfg.CSRF = CSRFConfig{MaxAge: -time.Second}
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := baseConfig(t)
			test.mutate(&cfg)
			if _, err := New(cfg); err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}

func TestNewBuildsHandler(t *testing.T) {
	cfg := baseConfig(t)
	cfg.Registration = RegistrationOpen

	module, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("Handler() must not be nil")
	}
}

func baseConfig(t *testing.T) Config {
	t.Helper()

	return Config{
		DB:           lazyPool(t),
		Logger:       logger.Nop(),
		Clock:        clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)),
		Registration: RegistrationClosed,
		BcryptCost:   10,
		RateLimit:    RateLimitConfig{Disable: true},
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
