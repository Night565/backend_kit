package bootstrap

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/access"
	"github.com/Night565/backend_kit/modules/media"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func NewMediaModule(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, clk clock.Clock, accessModule *access.Module, limiterFactory httpx.RateLimiterFactory) (*media.Module, error) {
	if clk == nil {
		clk = clock.New()
	}

	module, err := media.New(media.Config{
		DB:             pool,
		Logger:         log,
		Clock:          clk,
		Access:         accessModule,
		StorageDir:     cfg.Media.StorageDir,
		PublicBaseURL:  cfg.Media.PublicBaseURL,
		MaxUploadBytes: cfg.Media.MaxUploadBytes,
		MaxPixels:      cfg.Media.MaxPixels,
		MaxConcurrent:  cfg.Media.MaxConcurrent,
		Retention:      cfg.Media.Retention,
		CSRF: media.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
			Secure:  cfg.Auth.Cookie.Secure,
			Domain:  cfg.Auth.Cookie.Domain,
		},
		RateLimit: media.RateLimitConfig{
			Disable:        cfg.Media.RateLimit.Disable,
			LimiterFactory: limiterFactory,
			Upload: media.RateLimitRule{
				PerMinute: cfg.Media.RateLimit.Upload.PerMinute,
				Burst:     cfg.Media.RateLimit.Upload.Burst,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("media module: %w", err)
	}
	return module, nil
}
