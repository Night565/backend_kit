package bootstrap

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/cart"
	"github.com/Night565/backend_kit/modules/catalog"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func NewCartModule(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, clk clock.Clock, catalogModule *catalog.Module, publisher cart.EventPublisher, limiterFactory httpx.RateLimiterFactory) (*cart.Module, error) {
	if clk == nil {
		clk = clock.New()
	}
	if catalogModule == nil {
		return nil, fmt.Errorf("cart module: catalog is required")
	}

	module, err := cart.New(cart.Config{
		DB:        pool,
		Logger:    log,
		Clock:     clk,
		Catalog:   catalogSource{module: catalogModule},
		Publisher: publisher,
		Currency:  cfg.Cart.Currency,
		CSRF: cart.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
			Secure:  cfg.Auth.Cookie.Secure,
			Domain:  cfg.Auth.Cookie.Domain,
		},
		Cookie: cart.CookieConfig{
			Secure: cfg.Auth.Cookie.Secure,
			Domain: cfg.Auth.Cookie.Domain,
			MaxAge: cfg.Cart.GuestRetention,
		},
		RateLimit: cart.RateLimitConfig{
			Disable:        cfg.Cart.RateLimit.Disable,
			FailClosed:     cfg.Cart.RateLimit.FailClosed,
			LimiterFactory: limiterFactory,
			Mutations: cart.RateLimitRule{
				PerMinute: cfg.Cart.RateLimit.Mutations.PerMinute,
				Burst:     cfg.Cart.RateLimit.Mutations.Burst,
			},
		},
		MaxBodyBytes:       cfg.Cart.MaxBodyBytes,
		MaxItems:           cfg.Cart.MaxItems,
		MaxQuantityPerLine: cfg.Cart.MaxQuantityPerLine,
		GuestRetention:     cfg.Cart.GuestRetention,
	})
	if err != nil {
		return nil, fmt.Errorf("cart module: %w", err)
	}
	return module, nil
}

type catalogSource struct {
	module *catalog.Module
}

func (s catalogSource) Variants(ctx context.Context, ids []uuid.UUID) ([]cart.Variant, error) {
	variants, err := s.module.Variants(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make([]cart.Variant, 0, len(variants))
	for _, variant := range variants {
		result = append(result, cart.Variant{
			ID:              variant.ID,
			ProductID:       variant.ProductID,
			ProductSlug:     variant.ProductSlug,
			ProductTitle:    variant.ProductTitle,
			VariantTitle:    variant.Title,
			SKU:             variant.SKU,
			PriceAmount:     variant.PriceAmount,
			CompareAtAmount: variant.CompareAtAmount,
			Currency:        variant.Currency,
			Available:       variant.Available,
			CoverAssetID:    variant.CoverAssetID,
		})
	}
	return result, nil
}
