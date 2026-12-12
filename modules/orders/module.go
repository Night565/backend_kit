package orders

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/orders/internal/adapters/httpapi"
	"github.com/Night565/backend_kit/modules/orders/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/orders/internal/application"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type Module struct {
	service *application.Service
	handler *httpapi.Handler
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("orders: database pool is required")
	}
	if cfg.Cart == nil {
		return nil, fmt.Errorf("orders: cart is required")
	}
	if cfg.Catalog == nil {
		return nil, fmt.Errorf("orders: catalog is required")
	}
	if cfg.Access == nil {
		return nil, fmt.Errorf("orders: access authorizer is required")
	}
	if cfg.GuestToken == nil {
		return nil, fmt.Errorf("orders: guest token resolver is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Identity == nil {
		cfg.Identity = auth.IdentityFromContext
	}
	if cfg.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("orders: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if cfg.MaxItems < 0 {
		return nil, fmt.Errorf("orders: max items must not be negative")
	}
	if cfg.MaxItems == 0 {
		cfg.MaxItems = domain.MaxItems
	}
	if cfg.MaxItems > domain.MaxItems {
		return nil, fmt.Errorf("orders: max items must not exceed %d", domain.MaxItems)
	}
	if cfg.IdempotencyTTL < 0 {
		return nil, fmt.Errorf("orders: idempotency ttl must not be negative")
	}
	if cfg.IdempotencyTTL == 0 {
		cfg.IdempotencyTTL = 24 * time.Hour
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("orders: %w", err)
	}

	service, err := application.New(application.Config{
		Store:          store,
		Clock:          cfg.Clock,
		Logger:         cfg.Logger,
		Cart:           cartAdapter{cart: cfg.Cart},
		Catalog:        catalogAdapter{catalog: cfg.Catalog},
		Publisher:      cfg.Publisher,
		Currency:       cfg.Currency,
		DeliveryAmount: cfg.DeliveryAmount,
		MaxItems:       cfg.MaxItems,
	})
	if err != nil {
		return nil, fmt.Errorf("orders: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service:    service,
		Access:     cfg.Access,
		Identity:   httpapi.IdentityFunc(cfg.Identity),
		GuestToken: httpapi.GuestTokenFunc(cfg.GuestToken),
		CSRF: httpapi.CSRFConfig{
			Disable:    cfg.CSRF.Disable,
			CookieName: cfg.CSRF.CookieName,
			HeaderName: cfg.CSRF.HeaderName,
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			MaxAge:     cfg.CSRF.MaxAge,
		},
		RateLimit: httpapi.RateLimitConfig{
			Disable:        cfg.RateLimit.Disable,
			FailClosed:     cfg.RateLimit.FailClosed,
			Limiter:        cfg.RateLimit.Limiter,
			LimiterFactory: cfg.RateLimit.LimiterFactory,
			Checkout:       httpapi.RateLimitRule{PerMinute: cfg.RateLimit.Checkout.PerMinute, Burst: cfg.RateLimit.Checkout.Burst},
			Quote:          httpapi.RateLimitRule{PerMinute: cfg.RateLimit.Quote.PerMinute, Burst: cfg.RateLimit.Quote.Burst},
			Lookup:         httpapi.RateLimitRule{PerMinute: cfg.RateLimit.Lookup.PerMinute, Burst: cfg.RateLimit.Lookup.Burst},
		},
		IdempotencyStore: cfg.IdempotencyStore,
		IdempotencyTTL:   cfg.IdempotencyTTL,
		MaxBodyBytes:     cfg.MaxBodyBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("orders: %w", err)
	}

	return &Module{service: service, handler: handler}, nil
}

func (m *Module) Handler() http.Handler {
	return m.handler
}

type cartAdapter struct {
	cart Cart
}

func (a cartAdapter) CheckoutSnapshot(ctx context.Context, identity ports.CartIdentity) (ports.CartSnapshot, error) {
	snapshot, err := a.cart.CheckoutSnapshot(ctx, CartIdentity{UserID: identity.UserID, GuestToken: identity.GuestToken})
	if err != nil {
		return ports.CartSnapshot{}, err
	}
	return cartSnapshotToPorts(snapshot), nil
}

func (a cartAdapter) Checkout(ctx context.Context, tx database.DBTX, identity ports.CartIdentity, expectedVersion int64) (ports.CartCheckout, error) {
	result, err := a.cart.Checkout(ctx, tx, CartIdentity{UserID: identity.UserID, GuestToken: identity.GuestToken}, expectedVersion)
	if err != nil {
		return ports.CartCheckout{}, err
	}
	return ports.CartCheckout{
		CartSnapshot: cartSnapshotToPorts(result.CartSnapshot),
		Event:        result.Event,
	}, nil
}

func cartSnapshotToPorts(snapshot CartSnapshot) ports.CartSnapshot {
	lines := make([]ports.CartLine, 0, len(snapshot.Lines))
	for _, line := range snapshot.Lines {
		lines = append(lines, ports.CartLine{
			VariantID:            line.VariantID,
			ProductID:            line.ProductID,
			ProductSlug:          line.ProductSlug,
			ProductTitle:         line.ProductTitle,
			VariantTitle:         line.VariantTitle,
			SKU:                  line.SKU,
			CoverAssetID:         line.CoverAssetID,
			Quantity:             line.Quantity,
			AddedUnitPriceAmount: line.AddedUnitPriceAmount,
		})
	}
	return ports.CartSnapshot{
		CartID:          snapshot.CartID,
		UserID:          snapshot.UserID,
		Version:         snapshot.Version,
		Currency:        snapshot.Currency,
		Lines:           lines,
		GuestToken:      snapshot.GuestToken,
		ClearGuestToken: snapshot.ClearGuestToken,
	}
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

var _ ports.Cart = cartAdapter{}
var _ ports.Catalog = catalogAdapter{}
