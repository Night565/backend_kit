package catalog

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/catalog/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/catalog/internal/application"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type SchemaCheckConfig struct {
	DB       *pgxpool.Pool
	Logger   *slog.Logger
	Clock    clock.Clock
	Schema   Schema
	Currency string

	MaxVariantsPerProduct int
	MaxImagesPerProduct   int
	MaxAttributesBytes    int
}

type SchemaCheckOptions struct {
	Batch int
}

func CheckSchema(ctx context.Context, cfg SchemaCheckConfig, opts SchemaCheckOptions) (SchemaCheckResult, error) {
	if cfg.DB == nil {
		return SchemaCheckResult{}, fmt.Errorf("catalog: database pool is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return SchemaCheckResult{}, fmt.Errorf("catalog: %w", err)
	}
	service, err := application.New(application.Config{
		Store:    store,
		Logger:   cfg.Logger,
		Clock:    cfg.Clock,
		Schema:   cfg.Schema,
		Currency: cfg.Currency,
		Limits: domain.ProductLimits{
			MaxVariants:        cfg.MaxVariantsPerProduct,
			MaxImages:          cfg.MaxImagesPerProduct,
			MaxAttributesBytes: cfg.MaxAttributesBytes,
		},
	})
	if err != nil {
		return SchemaCheckResult{}, fmt.Errorf("catalog: %w", err)
	}

	result, err := service.CheckSchema(ctx, application.SchemaCheckOptions{Batch: opts.Batch})
	if err != nil {
		return SchemaCheckResult{}, err
	}
	issues := make([]SchemaIssue, 0, len(result.Issues))
	for _, issue := range result.Issues {
		issues = append(issues, SchemaIssue{
			ProductID: issue.ProductID,
			Slug:      issue.Slug,
			VariantID: issue.VariantID,
			Field:     issue.Field,
			Code:      issue.Code,
		})
	}
	return SchemaCheckResult{Checked: result.Checked, Issues: issues}, nil
}
