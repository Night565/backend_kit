package bootstrap

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/access"
	"github.com/Night565/backend_kit/modules/forms"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func NewFormsModule(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, clk clock.Clock, accessModule *access.Module, publisher forms.EventPublisher, limiterFactory httpx.RateLimiterFactory) (*forms.Module, error) {
	if clk == nil {
		clk = clock.New()
	}

	module, err := forms.New(forms.Config{
		DB:                 pool,
		Logger:             log,
		Clock:              clk,
		Access:             accessModule,
		Publisher:          publisher,
		MaxBodyBytes:       cfg.Forms.MaxBodyBytes,
		PublicMaxBodyBytes: cfg.Forms.PublicMaxBodyBytes,
		MaxDataBytes:       cfg.Forms.MaxDataBytes,
		Retention:          cfg.Forms.Retention,
		SpamRetention:      cfg.Forms.SpamRetention,
		DeletedRetention:   cfg.Forms.DeletedRetention,
		CSRF: forms.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
			Secure:  cfg.Auth.Cookie.Secure,
			Domain:  cfg.Auth.Cookie.Domain,
		},
		RateLimit: forms.RateLimitConfig{
			Disable:        cfg.Forms.RateLimit.Disable,
			FailClosed:     cfg.Forms.RateLimit.FailClosed,
			LimiterFactory: limiterFactory,
			Submit: forms.RateLimitRule{
				PerMinute: cfg.Forms.RateLimit.Submit.PerMinute,
				Burst:     cfg.Forms.RateLimit.Submit.Burst,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("forms module: %w", err)
	}
	return module, nil
}
