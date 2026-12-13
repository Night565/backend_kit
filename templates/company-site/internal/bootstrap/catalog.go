package bootstrap

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/modules/access"
	"github.com/Night565/backend_kit/modules/catalog"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/templates/company-site/internal/catalogmodel"
)

func NewCatalogModule(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, clk clock.Clock, accessModule *access.Module, publisher catalog.EventPublisher) (*catalog.Module, error) {
	if clk == nil {
		clk = clock.New()
	}

	module, err := catalog.New(catalog.Config{
		DB:                    pool,
		Logger:                log,
		Clock:                 clk,
		Access:                accessModule,
		Publisher:             publisher,
		Schema:                catalogmodel.Schema(),
		Currency:              cfg.Catalog.Currency,
		MaxBodyBytes:          cfg.Catalog.MaxBodyBytes,
		MaxVariantsPerProduct: cfg.Catalog.MaxVariantsPerProduct,
		MaxImagesPerProduct:   cfg.Catalog.MaxImagesPerProduct,
		MaxAttributesBytes:    cfg.Catalog.MaxAttributesBytes,
		MaxCategoryDepth:      cfg.Catalog.MaxCategoryDepth,
		ArchivedRetention:     cfg.Catalog.ArchivedRetention,
		CSRF: catalog.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
			Secure:  cfg.Auth.Cookie.Secure,
			Domain:  cfg.Auth.Cookie.Domain,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("catalog module: %w", err)
	}
	return module, nil
}
