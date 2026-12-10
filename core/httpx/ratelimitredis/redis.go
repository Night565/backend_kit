package ratelimitredis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const tokenBucketScript = `
local key = KEYS[1]
local now = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local burst = tonumber(ARGV[3])
local ttl = tonumber(ARGV[4])

local data = redis.call('HMGET', key, 'tokens', 'ts')
local tokens = tonumber(data[1])
local ts = tonumber(data[2])
if tokens == nil then
    tokens = burst
    ts = now
end
if now > ts then
    tokens = math.min(burst, tokens + ((now - ts) / 1000.0) * rate)
end

local allowed = 0
local retry = 0
if tokens >= 1 then
    tokens = tokens - 1
    allowed = 1
else
    retry = math.ceil(((1 - tokens) / rate) * 1000)
end

redis.call('HSET', key, 'tokens', tokens, 'ts', now)
redis.call('PEXPIRE', key, ttl)
return {allowed, retry}
`

type Config struct {
	Client redis.UniversalClient
	Rate   float64
	Burst  int
	Prefix string
	TTL    time.Duration
	Now    func() time.Time
}

type Limiter struct {
	client redis.UniversalClient
	rate   float64
	burst  int
	prefix string
	now    func() time.Time
	ttlMS  int64
}

func New(cfg Config) (*Limiter, error) {
	if cfg.Client == nil {
		return nil, fmt.Errorf("ratelimitredis: redis client is required")
	}
	if cfg.Rate <= 0 {
		return nil, fmt.Errorf("ratelimitredis: rate must be positive")
	}
	if cfg.Burst <= 0 {
		return nil, fmt.Errorf("ratelimitredis: burst must be positive")
	}
	if cfg.Prefix == "" {
		cfg.Prefix = "ratelimit"
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.TTL <= 0 {
		refill := time.Duration(float64(cfg.Burst) / cfg.Rate * float64(time.Second))
		cfg.TTL = refill + time.Minute
		if cfg.TTL < time.Minute {
			cfg.TTL = time.Minute
		}
	}
	ttlMS := cfg.TTL.Milliseconds()
	if ttlMS <= 0 {
		ttlMS = int64(time.Minute / time.Millisecond)
	}

	return &Limiter{
		client: cfg.Client,
		rate:   cfg.Rate,
		burst:  cfg.Burst,
		prefix: cfg.Prefix,
		now:    cfg.Now,
		ttlMS:  ttlMS,
	}, nil
}

func (l *Limiter) Allow(ctx context.Context, key string) (bool, time.Duration, error) {
	redisKey := l.prefix + ":" + normalizeKey(key)
	now := l.now().UnixMilli()

	result, err := l.client.Eval(ctx, tokenBucketScript, []string{redisKey},
		now, l.rate, l.burst, l.ttlMS,
	).Result()
	if err != nil {
		return false, 0, fmt.Errorf("ratelimitredis: eval: %w", err)
	}

	values, ok := result.([]any)
	if !ok || len(values) != 2 {
		return false, 0, fmt.Errorf("ratelimitredis: unexpected script result %T", result)
	}
	allowed, ok := toInt64(values[0])
	if !ok {
		return false, 0, fmt.Errorf("ratelimitredis: unexpected allowed value %T", values[0])
	}
	retryMS, ok := toInt64(values[1])
	if !ok {
		return false, 0, fmt.Errorf("ratelimitredis: unexpected retry value %T", values[1])
	}

	return allowed == 1, time.Duration(retryMS) * time.Millisecond, nil
}

func normalizeKey(key string) string {
	if key == "" {
		return "unknown"
	}
	if len(key) > 128 {
		sum := sha256.Sum256([]byte(key))
		return hex.EncodeToString(sum[:])
	}
	return key
}

func toInt64(value any) (int64, bool) {
	switch number := value.(type) {
	case int64:
		return number, true
	case int:
		return int64(number), true
	case uint64:
		return int64(number), true
	default:
		return 0, false
	}
}
