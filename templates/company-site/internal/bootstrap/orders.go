package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/cart"
	"github.com/Night565/backend_kit/modules/catalog"
	"github.com/Night565/backend_kit/modules/orders"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func NewOrdersModule(
	cfg *appconfig.Config,
	log *slog.Logger,
	pool *pgxpool.Pool,
	clk clock.Clock,
	accessModule interface {
		Require(string) func(http.Handler) http.Handler
	},
	cartModule *cart.Module,
	catalogModule *catalog.Module,
	publisher orders.EventPublisher,
	idempotencyStore httpx.IdempotencyStore,
	limiterFactory httpx.RateLimiterFactory,
) (*orders.Module, error) {
	if clk == nil {
		clk = clock.New()
	}
	if cartModule == nil {
		return nil, fmt.Errorf("orders module: cart is required")
	}
	if catalogModule == nil {
		return nil, fmt.Errorf("orders module: catalog is required")
	}
	if accessModule == nil {
		return nil, fmt.Errorf("orders module: access is required")
	}
	if idempotencyStore == nil {
		return nil, fmt.Errorf("orders module: idempotency store is required")
	}

	module, err := orders.New(orders.Config{
		DB:               pool,
		Logger:           log,
		Clock:            clk,
		Cart:             ordersCart{cart: cartModule},
		Catalog:          ordersCatalog{catalog: catalogModule},
		Access:           accessModule,
		Publisher:        publisher,
		Identity:         auth.IdentityFromContext,
		GuestToken:       cartModule.GuestToken,
		IdempotencyStore: idempotencyStore,
		IdempotencyTTL:   cfg.Orders.IdempotencyTTL,
		Currency:         cfg.Orders.Currency,
		DeliveryAmount:   cfg.Orders.DeliveryAmount,
		MaxBodyBytes:     cfg.Orders.MaxBodyBytes,
		MaxItems:         cfg.Orders.MaxItems,
		CSRF: orders.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
			Secure:  cfg.Auth.Cookie.Secure,
			Domain:  cfg.Auth.Cookie.Domain,
		},
		RateLimit: orders.RateLimitConfig{
			Disable:        cfg.Orders.RateLimit.Disable,
			FailClosed:     cfg.Orders.RateLimit.FailClosed,
			LimiterFactory: limiterFactory,
			Checkout: orders.RateLimitRule{
				PerMinute: cfg.Orders.RateLimit.Checkout.PerMinute,
				Burst:     cfg.Orders.RateLimit.Checkout.Burst,
			},
			Quote: orders.RateLimitRule{
				PerMinute: cfg.Orders.RateLimit.Quote.PerMinute,
				Burst:     cfg.Orders.RateLimit.Quote.Burst,
			},
			Lookup: orders.RateLimitRule{
				PerMinute: cfg.Orders.RateLimit.Lookup.PerMinute,
				Burst:     cfg.Orders.RateLimit.Lookup.Burst,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("orders module: %w", err)
	}
	return module, nil
}

type ordersCart struct {
	cart *cart.Module
}

func (a ordersCart) CheckoutSnapshot(ctx context.Context, identity orders.CartIdentity) (orders.CartSnapshot, error) {
	snapshot, err := a.cart.CheckoutSnapshot(ctx, cart.CheckoutIdentity{
		UserID:     identity.UserID,
		GuestToken: identity.GuestToken,
	})
	if err != nil {
		return orders.CartSnapshot{}, err
	}
	return ordersCartSnapshot(snapshot), nil
}

func (a ordersCart) Checkout(ctx context.Context, tx database.DBTX, identity orders.CartIdentity, expectedVersion int64) (orders.CartCheckout, error) {
	result, err := a.cart.Checkout(ctx, tx, cart.CheckoutIdentity{
		UserID:     identity.UserID,
		GuestToken: identity.GuestToken,
	}, expectedVersion)
	if err != nil {
		return orders.CartCheckout{}, err
	}
	return orders.CartCheckout{
		CartSnapshot: ordersCartSnapshot(result.CheckoutSnapshot),
		Event:        result.Event,
	}, nil
}

func ordersCartSnapshot(snapshot cart.CheckoutSnapshot) orders.CartSnapshot {
	lines := make([]orders.CartLine, 0, len(snapshot.Lines))
	for _, line := range snapshot.Lines {
		lines = append(lines, orders.CartLine{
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
	return orders.CartSnapshot{
		CartID:          snapshot.CartID,
		UserID:          snapshot.UserID,
		Version:         snapshot.Version,
		Currency:        snapshot.Currency,
		Lines:           lines,
		GuestToken:      snapshot.GuestToken,
		ClearGuestToken: snapshot.ClearGuestToken,
	}
}

type ordersCatalog struct {
	catalog *catalog.Module
}

func (a ordersCatalog) Variants(ctx context.Context, ids []uuid.UUID) ([]orders.Variant, error) {
	variants, err := a.catalog.Variants(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make([]orders.Variant, 0, len(variants))
	for _, variant := range variants {
		result = append(result, orders.Variant{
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
