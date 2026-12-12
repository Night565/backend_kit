package application

import (
	"context"
	stderrors "errors"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

const (
	DefaultSchemaCheckBatch = 100
	MaxSchemaCheckBatch     = 500
)

type SchemaCheckOptions struct {
	Batch int
}

type SchemaIssue struct {
	ProductID uuid.UUID
	Slug      string
	VariantID *uuid.UUID
	Field     string
	Code      string
}

type SchemaCheckResult struct {
	Checked int
	Issues  []SchemaIssue
}

func (s *Service) CheckSchema(ctx context.Context, opts SchemaCheckOptions) (SchemaCheckResult, error) {
	batch := opts.Batch
	if batch <= 0 {
		batch = DefaultSchemaCheckBatch
	}
	if batch > MaxSchemaCheckBatch {
		batch = MaxSchemaCheckBatch
	}

	result := SchemaCheckResult{Issues: make([]SchemaIssue, 0)}
	cursor := ports.ProductCursor{}
	for {
		items, err := s.store.Products().List(ctx, ports.ProductListFilter{
			Sort:   domain.ProductSortNew,
			Now:    s.clock.Now().UTC(),
			Limit:  batch + 1,
			Cursor: cursor,
		})
		if err != nil {
			return SchemaCheckResult{}, mapProductStoreError(err)
		}
		if len(items) == 0 {
			return result, nil
		}

		limit := batch
		if len(items) < limit {
			limit = len(items)
		}
		for _, item := range items[:limit] {
			product, err := s.store.Products().Get(ctx, item.ID)
			if err != nil {
				return SchemaCheckResult{}, mapProductStoreError(err)
			}
			result.Checked++
			if _, err := domain.NormalizeProductDraft(product.Draft(), s.schema, s.limits); err != nil {
				var fieldErr *domain.FieldError
				if !stderrors.As(err, &fieldErr) {
					return SchemaCheckResult{}, validationError(err)
				}
				result.Issues = append(result.Issues, SchemaIssue{
					ProductID: product.ID,
					Slug:      product.Slug,
					Field:     fieldErr.Field,
					Code:      fieldErr.Code,
				})
			}
		}

		if len(items) <= batch {
			return result, nil
		}
		last := items[batch-1]
		cursor = ports.ProductCursor{
			Sort: domain.ProductSortNew,
			Time: last.UpdatedAt,
			ID:   last.ID,
		}
	}
}
