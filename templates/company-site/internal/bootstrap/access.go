package bootstrap

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/modules/access"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func NewAccessModule(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, clk clock.Clock) (*access.Module, error) {
	if clk == nil {
		clk = clock.New()
	}

	module, err := access.New(access.Config{
		DB:     pool,
		Logger: log,
		Clock:  clk,
		CSRF: access.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
			Secure:  cfg.Auth.Cookie.Secure,
			Domain:  cfg.Auth.Cookie.Domain,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("access module: %w", err)
	}
	return module, nil
}
