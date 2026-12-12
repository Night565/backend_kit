package cart

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/cart/internal/adapters/httpapi"
	"github.com/Night565/backend_kit/modules/cart/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/cart/internal/application"
	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

type Module struct {
	service     *application.Service
	handler     *httpapi.Handler
	guestCookie string
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("cart: database pool is required")
	}
	if cfg.Catalog == nil {
		return nil, fmt.Errorf("cart: catalog is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	currency, err := domain.NormalizeCurrency(cfg.Currency)
	if err != nil {
		return nil, fmt.Errorf("cart: invalid currency: %w", err)
	}
	if cfg.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("cart: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if cfg.MaxItems < 0 {
		return nil, fmt.Errorf("cart: max items must not be negative")
	}
	if cfg.MaxItems == 0 {
		cfg.MaxItems = DefaultMaxItems
	}
	if cfg.MaxItems > domain.MaxItemsCeiling {
		return nil, fmt.Errorf("cart: max items must not exceed %d", domain.MaxItemsCeiling)
	}
	if cfg.MaxQuantityPerLine < 0 {
		return nil, fmt.Errorf("cart: max quantity per line must not be negative")
	}
	if cfg.MaxQuantityPerLine == 0 {
		cfg.MaxQuantityPerLine = DefaultMaxQuantityPerLine
	}
	if cfg.MaxQuantityPerLine > domain.MaxQuantityCeiling {
		return nil, fmt.Errorf("cart: max quantity per line must not exceed %d", domain.MaxQuantityCeiling)
	}
	if cfg.GuestRetention < 0 {
		return nil, fmt.Errorf("cart: guest retention must not be negative")
	}
	if cfg.GuestRetention == 0 {
		cfg.GuestRetention = DefaultGuestRetention
	}
	if cfg.Cookie.MaxAge < 0 {
		return nil, fmt.Errorf("cart: cookie max age must not be negative")
	}
	if cfg.Cookie.MaxAge == 0 {
		cfg.Cookie.MaxAge = cfg.GuestRetention
	}
	if cfg.CSRF.MaxAge < 0 {
		return nil, fmt.Errorf("cart: csrf max age must not be negative")
	}
	if cfg.RateLimit.Mutations.PerMinute < 0 || cfg.RateLimit.Mutations.Burst < 0 {
		return nil, fmt.Errorf("cart: rate limit must not be negative")
	}

	guestCookie := cfg.Cookie.Name
	if guestCookie == "" {
		if cfg.Cookie.Secure && cfg.Cookie.Domain == "" {
			guestCookie = "__Host-cart_token"
		} else {
			guestCookie = "cart_token"
		}
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("cart: %w", err)
	}

	service, err := application.New(application.Config{
		Store:          store,
		Clock:          cfg.Clock,
		Logger:         cfg.Logger,
		Catalog:        catalogAdapter{catalog: cfg.Catalog},
		Publisher:      cfg.Publisher,
		Currency:       currency,
		Limits:         domain.Limits{MaxItems: cfg.MaxItems, MaxQuantityPerLine: cfg.MaxQuantityPerLine},
		GuestRetention: cfg.GuestRetention,
	})
	if err != nil {
		return nil, fmt.Errorf("cart: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service:  service,
		Identity: auth.IdentityFromContext,
		CSRF: httpapi.CSRFConfig{
			Disable:    cfg.CSRF.Disable,
			CookieName: cfg.CSRF.CookieName,
			HeaderName: cfg.CSRF.HeaderName,
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			MaxAge:     cfg.CSRF.MaxAge,
		},
		Cookie: httpapi.CookieConfig{
			Name:     cfg.Cookie.Name,
			Domain:   cfg.Cookie.Domain,
			Secure:   cfg.Cookie.Secure,
			SameSite: cfg.Cookie.SameSite,
			MaxAge:   cfg.Cookie.MaxAge,
		},
		RateLimit: httpapi.RateLimitConfig{
			Disable:        cfg.RateLimit.Disable,
			FailClosed:     cfg.RateLimit.FailClosed,
			Limiter:        cfg.RateLimit.Limiter,
			LimiterFactory: cfg.RateLimit.LimiterFactory,
			Mutations: httpapi.RateLimitRule{
				PerMinute: cfg.RateLimit.Mutations.PerMinute,
				Burst:     cfg.RateLimit.Mutations.Burst,
			},
		},
		MaxBodyBytes:       cfg.MaxBodyBytes,
		MaxItems:           cfg.MaxItems,
		MaxQuantityPerLine: cfg.MaxQuantityPerLine,
	})
	if err != nil {
		return nil, fmt.Errorf("cart: %w", err)
	}

	return &Module{service: service, handler: handler, guestCookie: guestCookie}, nil
}

func (m *Module) Handler() http.Handler {
	return m.handler
}

type catalogAdapter struct {
	catalog Catalog
}

func (a catalogAdapter) Variants(ctx context.Context, ids []uuid.UUID) ([]ports.Variant, error) {
	variants, err := a.catalog.Variants(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make([]ports.Variant, 0, len(variants))
	for _, variant := range variants {
		result = append(result, ports.Variant{
			ID:              variant.ID,
			ProductID:       variant.ProductID,
			ProductSlug:     variant.ProductSlug,
			ProductTitle:    variant.ProductTitle,
			VariantTitle:    variant.VariantTitle,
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
