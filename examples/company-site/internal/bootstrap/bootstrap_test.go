package bootstrap

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
)

func TestNewRateLimiterMemory(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.RateLimit.Rate = 1
	cfg.RateLimit.Burst = 1

	limiter, closeLimiter, err := newRateLimiter(cfg)
	if err != nil {
		t.Fatalf("newRateLimiter: %v", err)
	}
	defer closeLimiter()

	ctx := context.Background()
	if allowed, _, err := limiter.Allow(ctx, "client"); err != nil || !allowed {
		t.Fatalf("first Allow = %v, %v", allowed, err)
	}
	if allowed, _, err := limiter.Allow(ctx, "client"); err != nil || allowed {
		t.Fatalf("second Allow = %v, %v", allowed, err)
	}
}

func TestNewRateLimiterDefaults(t *testing.T) {
	limiter, closeLimiter, err := newRateLimiter(&appconfig.Config{})
	if err != nil {
		t.Fatalf("newRateLimiter: %v", err)
	}
	defer closeLimiter()

	if allowed, _, err := limiter.Allow(context.Background(), "client"); err != nil || !allowed {
		t.Fatalf("Allow = %v, %v", allowed, err)
	}
}

func TestNewRateLimiterRedis(t *testing.T) {
	server := miniredis.RunT(t)

	cfg := &appconfig.Config{}
	cfg.RateLimit.RedisAddr = server.Addr()
	cfg.RateLimit.Prefix = "test"
	cfg.RateLimit.Rate = 1
	cfg.RateLimit.Burst = 1

	limiter, closeLimiter, err := newRateLimiter(cfg)
	if err != nil {
		t.Fatalf("newRateLimiter: %v", err)
	}
	defer closeLimiter()

	ctx := context.Background()
	if allowed, _, err := limiter.Allow(ctx, "client"); err != nil || !allowed {
		t.Fatalf("first Allow = %v, %v", allowed, err)
	}
	if allowed, _, err := limiter.Allow(ctx, "client"); err != nil || allowed {
		t.Fatalf("second Allow = %v, %v", allowed, err)
	}
}

func TestNewAuthModule(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.Auth.Registration = "open"
	cfg.Auth.BcryptCost = 10
	cfg.Auth.RateLimit.Disable = true

	module, err := NewAuthModule(cfg, logger.Nop(), lazyPool(t), clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatalf("NewAuthModule: %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("Handler() must not be nil")
	}
}

func TestNewNotificationsModuleDisabled(t *testing.T) {
	module, err := NewNotificationsModule(&appconfig.Config{}, logger.Nop(), lazyPool(t), nil, nil, nil)
	if err != nil {
		t.Fatalf("NewNotificationsModule: %v", err)
	}
	if module != nil {
		t.Fatal("module must be nil when notifications are disabled")
	}
}

func TestNewNotificationsModuleEnabled(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.Notifications.Enabled = true
	cfg.Notifications.From = "no-reply@example.com"
	cfg.Notifications.SMTP.Host = "127.0.0.1"
	cfg.Notifications.SMTP.Port = 1025
	cfg.Notifications.SMTP.TLS = "none"
	cfg.Auth.CSRF.Disable = true

	pool := lazyPool(t)
	clk := clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	accessModule, err := NewAccessModule(cfg, logger.Nop(), pool, clk)
	if err != nil {
		t.Fatalf("NewAccessModule: %v", err)
	}

	module, err := NewNotificationsModule(cfg, logger.Nop(), pool, clk, accessModule, nil)
	if err != nil {
		t.Fatalf("NewNotificationsModule: %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("Handler() must not be nil")
	}
	if err := module.Close(); err != nil {
		t.Fatalf("Close: %v", err)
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
