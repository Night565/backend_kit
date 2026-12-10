package ratelimitredis_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/Night565/backend_kit/core/httpx/ratelimitredis"
)

func newLimiter(t *testing.T, server *miniredis.Miniredis, cfg ratelimitredis.Config) *ratelimitredis.Limiter {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cfg.Client = client
	limiter, err := ratelimitredis.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return limiter
}

func TestLimiterAllowsBurstThenRejects(t *testing.T) {
	server := miniredis.RunT(t)
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	limiter := newLimiter(t, server, ratelimitredis.Config{
		Rate:  1,
		Burst: 2,
		Now:   func() time.Time { return now },
	})
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		allowed, _, err := limiter.Allow(ctx, "client")
		if err != nil || !allowed {
			t.Fatalf("request %d: allowed=%v err=%v", i, allowed, err)
		}
	}

	allowed, retryAfter, err := limiter.Allow(ctx, "client")
	if err != nil {
		t.Fatalf("third request: %v", err)
	}
	if allowed {
		t.Fatal("third request was allowed")
	}
	if retryAfter < time.Second || retryAfter > 1100*time.Millisecond {
		t.Fatalf("retryAfter = %v", retryAfter)
	}

	now = now.Add(time.Second)

	allowed, _, err = limiter.Allow(ctx, "client")
	if err != nil || !allowed {
		t.Fatalf("request after refill: allowed=%v err=%v", allowed, err)
	}
}

func TestLimiterIsSharedAcrossInstances(t *testing.T) {
	server := miniredis.RunT(t)
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	first := newLimiter(t, server, ratelimitredis.Config{Rate: 1, Burst: 1, Now: clock})
	second := newLimiter(t, server, ratelimitredis.Config{Rate: 1, Burst: 1, Now: clock})
	ctx := context.Background()

	allowed, _, err := first.Allow(ctx, "client")
	if err != nil || !allowed {
		t.Fatalf("first instance: allowed=%v err=%v", allowed, err)
	}

	allowed, _, err = second.Allow(ctx, "client")
	if err != nil {
		t.Fatalf("second instance: %v", err)
	}
	if allowed {
		t.Fatal("second instance ignored shared state")
	}
}

func TestLimiterIsolatesKeys(t *testing.T) {
	server := miniredis.RunT(t)
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	limiter := newLimiter(t, server, ratelimitredis.Config{
		Rate:  1,
		Burst: 1,
		Now:   func() time.Time { return now },
	})
	ctx := context.Background()

	if allowed, _, err := limiter.Allow(ctx, "a"); err != nil || !allowed {
		t.Fatalf("key a: allowed=%v err=%v", allowed, err)
	}
	if allowed, _, err := limiter.Allow(ctx, "b"); err != nil || !allowed {
		t.Fatalf("key b: allowed=%v err=%v", allowed, err)
	}
	if allowed, _, err := limiter.Allow(ctx, "a"); err != nil || allowed {
		t.Fatalf("key a second: allowed=%v err=%v", allowed, err)
	}
}

func TestLimiterSetsTTL(t *testing.T) {
	server := miniredis.RunT(t)
	limiter := newLimiter(t, server, ratelimitredis.Config{
		Rate:   1,
		Burst:  1,
		Prefix: "test",
		TTL:    time.Minute,
	})

	if allowed, _, err := limiter.Allow(context.Background(), "client"); err != nil || !allowed {
		t.Fatalf("allowed=%v err=%v", allowed, err)
	}

	ttl := server.TTL("test:client")
	if ttl <= 0 || ttl > time.Minute {
		t.Fatalf("ttl = %v", ttl)
	}
}

func TestNewValidation(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = client.Close() })

	cases := []ratelimitredis.Config{
		{Rate: 1, Burst: 1},
		{Client: client, Rate: 0, Burst: 1},
		{Client: client, Rate: 1, Burst: 0},
	}
	for _, cfg := range cases {
		if _, err := ratelimitredis.New(cfg); err == nil {
			t.Fatalf("expected an error for config %+v", cfg)
		}
	}
}

func TestLimiterReturnsRedisErrors(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
		MaxRetries:   -1,
	})
	t.Cleanup(func() { _ = client.Close() })

	limiter, err := ratelimitredis.New(ratelimitredis.Config{Client: client, Rate: 1, Burst: 1})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, _, err := limiter.Allow(context.Background(), "client"); err == nil {
		t.Fatal("expected a redis error")
	}
}
