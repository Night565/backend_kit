package bootstrap

import (
	"fmt"

	"github.com/redis/go-redis/v9"
	ratelimit "golang.org/x/time/rate"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/httpx/ratelimitredis"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

type limiterProvider struct {
	client redis.UniversalClient
	prefix string
}

func newLimiterProvider(cfg *appconfig.Config) (*limiterProvider, error) {
	prefix := cfg.RateLimit.Prefix
	if prefix == "" {
		prefix = "ratelimit"
	}
	if cfg.RateLimit.RedisAddr == "" {
		return &limiterProvider{prefix: prefix}, nil
	}
	client := redis.NewClient(&redis.Options{Addr: cfg.RateLimit.RedisAddr})
	return &limiterProvider{client: client, prefix: prefix}, nil
}

func (p *limiterProvider) Close() {
	if p != nil && p.client != nil {
		_ = p.client.Close()
	}
}

func (p *limiterProvider) Global(cfg *appconfig.Config) (httpx.RateLimiter, error) {
	rateValue := cfg.RateLimit.Rate
	if rateValue <= 0 {
		rateValue = 50
	}
	burst := cfg.RateLimit.Burst
	if burst <= 0 {
		burst = 100
	}

	if p == nil || p.client == nil {
		return httpx.NewMemoryRateLimiter(httpx.RateLimitConfig{
			Rate:  ratelimit.Limit(rateValue),
			Burst: burst,
		})
	}

	limiter, err := ratelimitredis.New(ratelimitredis.Config{
		Client: p.client,
		Rate:   rateValue,
		Burst:  burst,
		Prefix: p.prefix,
	})
	if err != nil {
		return nil, fmt.Errorf("bootstrap: global rate limiter: %w", err)
	}
	return limiter, nil
}

func (p *limiterProvider) Module(scope string, perMinute, burst int) (httpx.RateLimiter, error) {
	if p == nil || p.client == nil {
		return nil, nil
	}
	if perMinute <= 0 || burst <= 0 {
		return nil, fmt.Errorf("bootstrap: %s rate limit must be positive", scope)
	}
	limiter, err := ratelimitredis.New(ratelimitredis.Config{
		Client: p.client,
		Rate:   float64(perMinute) / 60,
		Burst:  burst,
		Prefix: p.prefix + ":module:" + scope,
	})
	if err != nil {
		return nil, fmt.Errorf("bootstrap: %s rate limiter: %w", scope, err)
	}
	return limiter, nil
}
