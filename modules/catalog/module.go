package catalog

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/catalog/internal/adapters/audit"
	"github.com/Night565/backend_kit/modules/catalog/internal/adapters/httpapi"
	"github.com/Night565/backend_kit/modules/catalog/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/catalog/internal/application"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type Module struct {
	service *application.Service
	handler *httpapi.Handler
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("catalog: database pool is required")
	}
	if cfg.Access == nil {
		return nil, fmt.Errorf("catalog: authorizer is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}

	if cfg.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("catalog: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if cfg.MaxVariantsPerProduct < 0 {
		return nil, fmt.Errorf("catalog: max variants per product must not be negative")
	}
	if cfg.MaxVariantsPerProduct == 0 {
		cfg.MaxVariantsPerProduct = DefaultMaxVariantsPerProduct
	}
	if cfg.MaxImagesPerProduct < 0 {
		return nil, fmt.Errorf("catalog: max images per product must not be negative")
	}
	if cfg.MaxImagesPerProduct == 0 {
		cfg.MaxImagesPerProduct = DefaultMaxImagesPerProduct
	}
	if cfg.MaxAttributesBytes < 0 {
		return nil, fmt.Errorf("catalog: max attributes bytes must not be negative")
	}
	if cfg.MaxAttributesBytes == 0 {
		cfg.MaxAttributesBytes = DefaultMaxAttributesBytes
	}
	if int64(cfg.MaxAttributesBytes) >= cfg.MaxBodyBytes {
		return nil, fmt.Errorf("catalog: max attributes bytes must be less than max body bytes")
	}
	if cfg.MaxCategoryDepth < 0 {
		return nil, fmt.Errorf("catalog: max category depth must not be negative")
	}
	if cfg.MaxCategoryDepth == 0 {
		cfg.MaxCategoryDepth = DefaultMaxCategoryDepth
	}
	if cfg.ArchivedRetention < 0 {
		return nil, fmt.Errorf("catalog: archived retention must not be negative")
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}

	auditor := ports.Auditor(audit.New(cfg.Logger))
	if cfg.Auditor != nil {
		auditor = publicAuditor{auditor: cfg.Auditor}
	}
	var publisher ports.EventPublisher
	if cfg.Publisher != nil {
		publisher = cfg.Publisher
	}

	service, err := application.New(application.Config{
		Store:            store,
		Clock:            cfg.Clock,
		Logger:           cfg.Logger,
		Auditor:          auditor,
		Publisher:        publisher,
		Schema:           cfg.Schema,
		Currency:         cfg.Currency,
		MaxCategoryDepth: cfg.MaxCategoryDepth,
		Limits: domain.ProductLimits{
			MaxVariants:        cfg.MaxVariantsPerProduct,
			MaxImages:          cfg.MaxImagesPerProduct,
			MaxAttributesBytes: cfg.MaxAttributesBytes,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service: service,
		Access:  cfg.Access,
		Clock:   cfg.Clock,
		CSRF: httpapi.CSRFConfig{
			Disable:    cfg.CSRF.Disable,
			CookieName: cfg.CSRF.CookieName,
			HeaderName: cfg.CSRF.HeaderName,
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			MaxAge:     cfg.CSRF.MaxAge,
		},
		MaxBodyBytes: cfg.MaxBodyBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}

	return &Module{
		service: service,
		handler: handler,
	}, nil
}

func (m *Module) Handler() http.Handler {
	return m.handler
}

func (m *Module) SitemapRefs(ctx context.Context, cursor string, limit int) (SitemapRefsPage, error) {
	result, err := m.service.SitemapRefs(ctx, application.SitemapRefsInput{
		Limit:  limit,
		Cursor: cursor,
	})
	if err != nil {
		return SitemapRefsPage{}, err
	}
	refs := make([]SitemapRef, 0, len(result.Refs))
	for _, ref := range result.Refs {
		refs = append(refs, SitemapRef{
			Kind:      ref.Kind,
			ID:        ref.ID,
			Slug:      ref.Slug,
			UpdatedAt: ref.UpdatedAt,
			NoIndex:   ref.NoIndex,
		})
	}
	return SitemapRefsPage{Refs: refs, NextCursor: result.NextCursor}, nil
}

func (m *Module) Variants(ctx context.Context, ids []uuid.UUID) ([]VariantSnapshot, error) {
	variants, err := m.service.Variants(ctx, ids)
	if err != nil {
		return nil, err
	}
	snapshots := make([]VariantSnapshot, 0, len(variants))
	for _, variant := range variants {
		snapshots = append(snapshots, VariantSnapshot{
			ID:              variant.ID,
			ProductID:       variant.ProductID,
			ProductSlug:     variant.ProductSlug,
			ProductTitle:    variant.ProductTitle,
			Title:           variant.Title,
			SKU:             variant.SKU,
			PriceAmount:     variant.PriceAmount,
			CompareAtAmount: variant.CompareAtAmount,
			Currency:        variant.Currency,
			Available:       variant.Available,
			CoverAssetID:    variant.CoverAssetID,
		})
	}
	return snapshots, nil
}
