package bootstrap

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"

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
