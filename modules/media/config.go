package media

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
)

const (
	DefaultMaxUploadBytes = 15 << 20
	DefaultMaxBodyBytes   = DefaultMaxUploadBytes + (2 << 20)
	DefaultMaxPixels      = 24_000_000
	DefaultMaxDimension   = 8192
	DefaultMaxConcurrent  = 2
	DefaultRetention      = 7 * 24 * time.Hour
)

type Authorizer interface {
	Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
	Require(permission string) func(http.Handler) http.Handler
}

type BlobStore interface {
	Put(ctx context.Context, key string, data []byte) error
	Open(ctx context.Context, key string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, key string) error
}

type VariantSpec struct {
	Name     string
	LongEdge int
}

func DefaultVariantSpecs() []VariantSpec {
	return []VariantSpec{
		{Name: "thumb", LongEdge: 400},
		{Name: "large", LongEdge: 1600},
	}
}

type RateLimitRule struct {
	PerMinute int
	Burst     int
}

type RateLimitConfig struct {
	Disable        bool
	Limiter        httpx.RateLimiter
	LimiterFactory httpx.RateLimiterFactory
	Upload         RateLimitRule
}

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
}

type Config struct {
	DB     *pgxpool.Pool
	Logger *slog.Logger
	Clock  clock.Clock
	Access Authorizer

	StorageDir string
	Storage    BlobStore

	PublicBaseURL  string
	MaxUploadBytes int64
	MaxBodyBytes   int64
	MaxPixels      int64
	MaxConcurrent  int
	AllowedTypes   []string
	Variants       []VariantSpec
	Retention      time.Duration

	CSRF      CSRFConfig
	RateLimit RateLimitConfig
	Auditor   Auditor
}

type CleanupConfig struct {
	DB         *pgxpool.Pool
	Logger     *slog.Logger
	Clock      clock.Clock
	StorageDir string
	Storage    BlobStore
	Retention  time.Duration
}

type CleanupOptions struct {
	Batch     int
	Retention time.Duration
}

type CleanupResult struct {
	Intents int
	Assets  int
	Blobs   int
}
