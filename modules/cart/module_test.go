package cart_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/cart"
)

type emptyCatalog struct{}

func (emptyCatalog) Variants(context.Context, []uuid.UUID) ([]cart.Variant, error) {
	return nil, nil
}

func minConfig() cart.Config {
	return cart.Config{
		Catalog:  emptyCatalog{},
		Currency: "RUB",
		CSRF:     cart.CSRFConfig{Disable: true},
		Cookie:   cart.CookieConfig{MaxAge: time.Hour},
		RateLimit: cart.RateLimitConfig{
			Disable: true,
		},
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

func TestNewRequiresDependencies(t *testing.T) {
	pool := lazyPool(t)

	cfg := minConfig()
	if _, err := cart.New(cfg); err == nil {
		t.Fatal("New without database must fail")
	}

	cfg.DB = pool
	if _, err := cart.New(cfg); err != nil {
		t.Fatalf("New with minimal config: %v", err)
	}

	cfg = minConfig()
	cfg.DB = pool
	cfg.Catalog = nil
	if _, err := cart.New(cfg); err == nil {
		t.Fatal("New without catalog must fail")
	}
}

func TestNewValidatesConfig(t *testing.T) {
	pool := lazyPool(t)

	tests := []struct {
		name   string
		mutate func(*cart.Config)
	}{
		{name: "currency", mutate: func(cfg *cart.Config) { cfg.Currency = "RUBL" }},
		{name: "max body", mutate: func(cfg *cart.Config) { cfg.MaxBodyBytes = -1 }},
		{name: "max items", mutate: func(cfg *cart.Config) { cfg.MaxItems = -1 }},
		{name: "max quantity", mutate: func(cfg *cart.Config) { cfg.MaxQuantityPerLine = -1 }},
		{name: "guest retention", mutate: func(cfg *cart.Config) { cfg.GuestRetention = -time.Hour }},
		{name: "cookie max age", mutate: func(cfg *cart.Config) { cfg.Cookie.MaxAge = -time.Hour }},
		{name: "csrf max age", mutate: func(cfg *cart.Config) { cfg.CSRF.MaxAge = -time.Hour }},
		{name: "rate limit", mutate: func(cfg *cart.Config) { cfg.RateLimit.Mutations.Burst = -1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := minConfig()
			cfg.DB = pool
			cfg.Logger = logger.Nop()
			test.mutate(&cfg)
			if _, err := cart.New(cfg); err == nil {
				t.Fatal("New must fail")
			}
		})
	}
}

func TestNewAppliesDefaults(t *testing.T) {
	pool := lazyPool(t)
	cfg := cart.Config{DB: pool, Catalog: emptyCatalog{}, CSRF: cart.CSRFConfig{Disable: true}, RateLimit: cart.RateLimitConfig{Disable: true}}
	module, err := cart.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("handler is nil")
	}
}
