package orders_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/orders"
)

type emptyAccess struct{}

func (emptyAccess) Require(string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

type emptyCart struct{}

func (emptyCart) CheckoutSnapshot(context.Context, orders.CartIdentity) (orders.CartSnapshot, error) {
	return orders.CartSnapshot{}, nil
}

func (emptyCart) Checkout(context.Context, database.DBTX, orders.CartIdentity, int64) (orders.CartCheckout, error) {
	return orders.CartCheckout{}, nil
}

type emptyCatalog struct{}

func (emptyCatalog) Variants(context.Context, []uuid.UUID) ([]orders.Variant, error) {
	return nil, nil
}

func minConfig() orders.Config {
	return orders.Config{
		Cart:             emptyCart{},
		Catalog:          emptyCatalog{},
		Access:           emptyAccess{},
		GuestToken:       func(*http.Request) string { return "" },
		IdempotencyStore: httpx.NewMemoryIdempotencyStore(),
		Currency:         "RUB",
		CSRF:             orders.CSRFConfig{Disable: true},
		RateLimit:        orders.RateLimitConfig{Disable: true},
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
	if _, err := orders.New(cfg); err == nil {
		t.Fatal("New without database must fail")
	}

	cfg.DB = pool
	if _, err := orders.New(cfg); err != nil {
		t.Fatalf("New with minimal config: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*orders.Config)
	}{
		{name: "cart", mutate: func(cfg *orders.Config) { cfg.Cart = nil }},
		{name: "catalog", mutate: func(cfg *orders.Config) { cfg.Catalog = nil }},
		{name: "access", mutate: func(cfg *orders.Config) { cfg.Access = nil }},
		{name: "guest token", mutate: func(cfg *orders.Config) { cfg.GuestToken = nil }},
		{name: "idempotency", mutate: func(cfg *orders.Config) { cfg.IdempotencyStore = nil }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := minConfig()
			cfg.DB = pool
			cfg.Logger = logger.Nop()
			test.mutate(&cfg)
			if _, err := orders.New(cfg); err == nil {
				t.Fatal("New must fail")
			}
		})
	}
}

func TestNewValidatesConfig(t *testing.T) {
	pool := lazyPool(t)
	tests := []struct {
		name   string
		mutate func(*orders.Config)
	}{
		{name: "currency", mutate: func(cfg *orders.Config) { cfg.Currency = "RUBL" }},
		{name: "delivery", mutate: func(cfg *orders.Config) { cfg.DeliveryAmount = -1 }},
		{name: "max body", mutate: func(cfg *orders.Config) { cfg.MaxBodyBytes = -1 }},
		{name: "max items", mutate: func(cfg *orders.Config) { cfg.MaxItems = -1 }},
		{name: "idempotency ttl", mutate: func(cfg *orders.Config) { cfg.IdempotencyTTL = -1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := minConfig()
			cfg.DB = pool
			test.mutate(&cfg)
			if _, err := orders.New(cfg); err == nil {
				t.Fatal("New must fail")
			}
		})
	}
}

func TestNewAppliesDefaults(t *testing.T) {
	pool := lazyPool(t)
	cfg := minConfig()
	cfg.DB = pool
	module, err := orders.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("handler is nil")
	}
}
