package bootstrap

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func NewAuthModule(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, clk clock.Clock, notifier auth.PasswordResetNotifier, limiterFactory httpx.RateLimiterFactory) (*auth.Module, error) {
	if clk == nil {
		clk = clock.New()
	}

	module, err := auth.New(auth.Config{
		DB:           pool,
		Logger:       log,
		Clock:        clk,
		Registration: auth.RegistrationMode(cfg.Auth.Registration),
		SessionTTL:   cfg.Auth.SessionTTL,
		IdleTTL:      cfg.Auth.IdleTTL,
		MaxSessions:  cfg.Auth.MaxSessions,
		BcryptCost:   cfg.Auth.BcryptCost,
		Cookie: auth.CookieConfig{
			Secure: cfg.Auth.Cookie.Secure,
			Domain: cfg.Auth.Cookie.Domain,
		},
		CSRF: auth.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
		},
		RateLimit: auth.RateLimitConfig{
			Disable:        cfg.Auth.RateLimit.Disable,
			LimiterFactory: limiterFactory,
			Register:       authRule(cfg.Auth.RateLimit.Register),
			Login:          authRule(cfg.Auth.RateLimit.Login),
			PasswordChange: authRule(cfg.Auth.RateLimit.PasswordChange),
			PasswordForgot: authRule(cfg.Auth.RateLimit.PasswordForgot),
			PasswordReset:  authRule(cfg.Auth.RateLimit.PasswordReset),
		},
		MaxBodyBytes: cfg.Auth.MaxBodyBytes,
		PasswordReset: auth.PasswordResetConfig{
			Enabled:   cfg.Auth.PasswordReset.Enabled,
			TTL:       cfg.Auth.PasswordReset.TTL,
			Retention: cfg.Auth.PasswordReset.Retention,
			Notifier:  notifier,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("auth module: %w", err)
	}
	return module, nil
}

func authRule(rule appconfig.AuthRule) auth.RateLimitRule {
	return auth.RateLimitRule{
		PerMinute: rule.PerMinute,
		Burst:     rule.Burst,
	}
}
