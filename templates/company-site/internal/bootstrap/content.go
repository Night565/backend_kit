package bootstrap

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/modules/access"
	"github.com/Night565/backend_kit/modules/content"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func NewContentModule(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, clk clock.Clock, accessModule *access.Module, publisher content.EventPublisher) (*content.Module, error) {
	if clk == nil {
		clk = clock.New()
	}

	module, err := content.New(content.Config{
		DB:                pool,
		Logger:            log,
		Clock:             clk,
		Access:            accessModule,
		Publisher:         publisher,
		MaxBodyBytes:      cfg.Content.MaxBodyBytes,
		MaxContentBytes:   cfg.Content.MaxContentBytes,
		RevisionsPerEntry: cfg.Content.RevisionsPerEntry,
		ArchivedRetention: cfg.Content.ArchivedRetention,
		CSRF: content.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
			Secure:  cfg.Auth.Cookie.Secure,
			Domain:  cfg.Auth.Cookie.Domain,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("content module: %w", err)
	}
	return module, nil
}
