package application

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type CreateProductInput struct {
	ActorID uuid.UUID
	Draft   domain.ProductDraft
}

func (s *Service) CreateProduct(ctx context.Context, in CreateProductInput) (domain.Product, error) {
	if in.ActorID == uuid.Nil {
		return domain.Product{}, apperrors.Unauthorized("Authentication required")
	}
	draft, err := domain.NormalizeProductDraft(in.Draft, s.schema, s.limits)
	if err != nil {
		return domain.Product{}, validationError(err)
	}
	for index, variant := range draft.Variants {
		if variant.ID != nil {
			return domain.Product{}, apperrors.Validation(apperrors.Detail{
				Field: "variants." + strconv.Itoa(index) + ".id",
				Code:  "invalid",
			})
		}
	}

	id, err := uuid.NewV7()
	if err != nil {
		return domain.Product{}, apperrors.Internal(err)
	}
	now := s.clock.Now().UTC()
	product := domain.Product{
		ID:        id,
		Status:    domain.StatusDraft,
		Currency:  s.currency,
		Version:   1,
		CreatedBy: &in.ActorID,
		CreatedAt: now,
		UpdatedAt: now,
	}
	product.ApplyDraft(draft)

	variants := make([]domain.Variant, 0, len(draft.Variants))
	for _, variantDraft := range draft.Variants {
		variantID, err := uuid.NewV7()
		if err != nil {
			return domain.Product{}, apperrors.Internal(err)
		}
		variants = append(variants, domain.Variant{
			ID:              variantID,
			ProductID:       id,
			SKU:             variantDraft.SKU,
			Title:           variantDraft.Title,
			OptionValues:    variantDraft.OptionValues,
			PriceAmount:     variantDraft.PriceAmount,
			CompareAtAmount: variantDraft.CompareAtAmount,
			Available:       variantDraft.Available,
			Position:        variantDraft.Position,
			CreatedAt:       now,
			UpdatedAt:       now,
		})
	}
	product.Variants = variants
	product.PriceFromAmount, product.PriceToAmount = product.PriceRange()

	var created domain.Product
	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		if err := s.validateCategoryIDs(ctx, store, product.CategoryIDs); err != nil {
			return err
		}
		var insertErr error
		created, insertErr = store.Products().Insert(ctx, product)
		return insertErr
	})
	if err != nil {
		return domain.Product{}, mapProductStoreError(err)
	}

	s.auditProduct(ctx, ports.ActionProductCreated, in.ActorID, created.ID, created.Version)
	return created, nil
}

type UpdateProductInput struct {
	ActorID                uuid.UUID
	ProductID              uuid.UUID
	ExpectedVersion        int64
	Draft                  domain.ProductDraft
	ArchiveMissingVariants bool
}

func (s *Service) UpdateProduct(ctx context.Context, in UpdateProductInput) (domain.Product, error) {
	if in.ActorID == uuid.Nil {
		return domain.Product{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Product{}, apperrors.PreconditionFailed("If-Match header is required")
	}
	draft, err := domain.NormalizeProductDraft(in.Draft, s.schema, s.limits)
	if err != nil {
		return domain.Product{}, validationError(err)
	}
	now := s.clock.Now().UTC()

	var (
		updated domain.Product
		oldSlug string
	)
	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		current, err := store.Products().GetForUpdate(ctx, in.ProductID)
		if err != nil {
			return err
		}
		if current.Status == domain.StatusArchived {
			return apperrors.Conflict("Archived product cannot be edited")
		}
		if err := s.validateCategoryIDs(ctx, store, draft.CategoryIDs); err != nil {
			return err
		}
		variants, err := mergeProductVariants(current, draft, in.ArchiveMissingVariants, now)
		if err != nil {
			return err
		}
		if current.Status == domain.StatusPublished && activeVariantCount(variants) == 0 {
			return apperrors.Conflict("Published product must keep at least one active variant")
		}
		if err := domain.ValidateActiveVariants(draft.Options, variants); err != nil {
			return err
		}

		oldSlug = current.Slug
		current.ApplyDraft(draft)
		current.Variants = variants
		current.UpdatedAt = now
		current.PriceFromAmount, current.PriceToAmount = current.PriceRange()
		updated, err = store.Products().Update(ctx, current, in.ExpectedVersion)
		return err
	})
	if err != nil {
		return domain.Product{}, mapProductStoreError(err)
	}

	s.auditProduct(ctx, ports.ActionProductUpdated, in.ActorID, updated.ID, updated.Version)
	if oldSlug != updated.Slug {
		s.publish(ctx, ports.ProductSlugChangedEvent{
			ProductID: updated.ID,
			OldSlug:   oldSlug,
			NewSlug:   updated.Slug,
			Version:   updated.Version,
			At:        updated.UpdatedAt,
			ActorID:   in.ActorID,
		})
	}
	if updated.Status == domain.StatusPublished {
		s.publish(ctx, ports.ProductUpdatedEvent{
			ProductID: updated.ID,
			Slug:      updated.Slug,
			Version:   updated.Version,
			At:        updated.UpdatedAt,
			ActorID:   in.ActorID,
		})
	}
	return updated, nil
}

type PublishProductInput struct {
	ActorID         uuid.UUID
	ProductID       uuid.UUID
	ExpectedVersion int64
	PublishedAt     *time.Time
}

func (s *Service) PublishProduct(ctx context.Context, in PublishProductInput) (domain.Product, error) {
	if in.ActorID == uuid.Nil {
		return domain.Product{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Product{}, apperrors.PreconditionFailed("If-Match header is required")
	}
	now := s.clock.Now().UTC()
	publishedAt := now
	if in.PublishedAt != nil {
		publishedAt = in.PublishedAt.UTC()
	}

	var updated domain.Product
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		current, err := store.Products().GetForUpdate(ctx, in.ProductID)
		if err != nil {
			return err
		}
		if current.Version != in.ExpectedVersion {
			return ports.ErrConflict
		}
		if current.Status == domain.StatusArchived {
			return apperrors.Conflict("Archived product cannot be published")
		}
		if err := current.ValidatePublish(s.schema); err != nil {
			return err
		}
		updated, err = store.Products().MarkPublished(ctx, in.ProductID, in.ExpectedVersion, publishedAt, now)
		return err
	})
	if err != nil {
		return domain.Product{}, mapProductStoreError(err)
	}

	s.auditProduct(ctx, ports.ActionProductPublished, in.ActorID, updated.ID, updated.Version)
	if publishedAt.After(now) {
		s.publish(ctx, ports.ProductScheduledEvent{
			ProductID:   updated.ID,
			Slug:        updated.Slug,
			Version:     updated.Version,
			PublishedAt: publishedAt,
			ActorID:     in.ActorID,
		})
	} else {
		s.publish(ctx, ports.ProductPublishedEvent{
			ProductID:   updated.ID,
			Slug:        updated.Slug,
			Version:     updated.Version,
			PublishedAt: publishedAt,
			ActorID:     in.ActorID,
		})
	}
	return updated, nil
}

type UnpublishProductInput struct {
	ActorID         uuid.UUID
	ProductID       uuid.UUID
	ExpectedVersion int64
}

func (s *Service) UnpublishProduct(ctx context.Context, in UnpublishProductInput) (domain.Product, error) {
	if in.ActorID == uuid.Nil {
		return domain.Product{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Product{}, apperrors.PreconditionFailed("If-Match header is required")
	}
	now := s.clock.Now().UTC()

	var updated domain.Product
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		current, err := store.Products().GetForUpdate(ctx, in.ProductID)
		if err != nil {
			return err
		}
		if current.Version != in.ExpectedVersion {
			return ports.ErrConflict
		}
		if current.Status != domain.StatusPublished {
			return apperrors.Conflict("Product is not published")
		}
		updated, err = store.Products().ClearPublication(ctx, in.ProductID, in.ExpectedVersion, domain.StatusDraft, now)
		return err
	})
	if err != nil {
		return domain.Product{}, mapProductStoreError(err)
	}

	s.auditProduct(ctx, ports.ActionProductUnpublished, in.ActorID, updated.ID, updated.Version)
	s.publish(ctx, ports.ProductUnpublishedEvent{
		ProductID: updated.ID,
		Slug:      updated.Slug,
		Version:   updated.Version,
		Reason:    "unpublished",
		At:        updated.UpdatedAt,
		ActorID:   in.ActorID,
	})
	return updated, nil
}

type ArchiveProductInput struct {
	ActorID         uuid.UUID
	ProductID       uuid.UUID
	ExpectedVersion int64
}

func (s *Service) ArchiveProduct(ctx context.Context, in ArchiveProductInput) error {
	if in.ActorID == uuid.Nil {
		return apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return apperrors.PreconditionFailed("If-Match header is required")
	}
	now := s.clock.Now().UTC()

	var (
		archived  domain.Product
		wasPublic bool
	)
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		current, err := store.Products().GetForUpdate(ctx, in.ProductID)
		if err != nil {
			return err
		}
		if current.Status == domain.StatusArchived {
			archived = current
			return nil
		}
		if current.Version != in.ExpectedVersion {
			return ports.ErrConflict
		}
		wasPublic = current.Status == domain.StatusPublished
		archived, err = store.Products().ClearPublication(ctx, in.ProductID, in.ExpectedVersion, domain.StatusArchived, now)
		return err
	})
	if err != nil {
		return mapProductStoreError(err)
	}

	s.auditProduct(ctx, ports.ActionProductArchived, in.ActorID, archived.ID, archived.Version)
	if wasPublic {
		s.publish(ctx, ports.ProductUnpublishedEvent{
			ProductID: archived.ID,
			Slug:      archived.Slug,
			Version:   archived.Version,
			Reason:    "archived",
			At:        archived.UpdatedAt,
			ActorID:   in.ActorID,
		})
	}
	return nil
}

type UnarchiveProductInput struct {
	ActorID         uuid.UUID
	ProductID       uuid.UUID
	ExpectedVersion int64
}

func (s *Service) UnarchiveProduct(ctx context.Context, in UnarchiveProductInput) (domain.Product, error) {
	if in.ActorID == uuid.Nil {
		return domain.Product{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Product{}, apperrors.PreconditionFailed("If-Match header is required")
	}
	now := s.clock.Now().UTC()

	var updated domain.Product
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		current, err := store.Products().GetForUpdate(ctx, in.ProductID)
		if err != nil {
			return err
		}
		if current.Status != domain.StatusArchived {
			return apperrors.Conflict("Product is not archived")
		}
		if current.Version != in.ExpectedVersion {
			return ports.ErrConflict
		}
		updated, err = store.Products().Unarchive(ctx, in.ProductID, in.ExpectedVersion, now)
		return err
	})
	if err != nil {
		return domain.Product{}, mapProductStoreError(err)
	}

	s.auditProduct(ctx, ports.ActionProductUnarchived, in.ActorID, updated.ID, updated.Version)
	return updated, nil
}

func (s *Service) GetProduct(ctx context.Context, id uuid.UUID) (domain.Product, error) {
	product, err := s.store.Products().Get(ctx, id)
	if err != nil {
		return domain.Product{}, mapProductStoreError(err)
	}
	return product, nil
}

type ListProductsInput struct {
	Public    bool
	Status    string
	Category  string
	Query     string
	MinPrice  *int64
	MaxPrice  *int64
	Available *bool
	Featured  *bool
	Sort      string
	Limit     int
	Cursor    string
}

type ProductListResult struct {
	Products   []ports.ProductListItem
	NextCursor string
}

func (s *Service) ListProducts(ctx context.Context, in ListProductsInput) (ProductListResult, error) {
	sort := domain.ProductSortNew
	if strings.TrimSpace(in.Sort) != "" {
		parsed, err := domain.ParseProductSort(in.Sort)
		if err != nil {
			return ProductListResult{}, validationError(err)
		}
		sort = parsed
	}

	var status domain.EffectiveStatus
	if !in.Public && strings.TrimSpace(in.Status) != "" {
		parsed, err := domain.ParseEffectiveStatus(in.Status)
		if err != nil {
			return ProductListResult{}, validationError(err)
		}
		status = parsed
	}

	query := strings.TrimSpace(in.Query)
	if query != "" {
		length := len([]rune(query))
		if length < 2 {
			return ProductListResult{}, apperrors.Validation(apperrors.Detail{Field: "q", Code: "min"})
		}
		if length > 100 {
			return ProductListResult{}, apperrors.Validation(apperrors.Detail{Field: "q", Code: "max"})
		}
	}

	if in.MinPrice != nil && *in.MinPrice < 0 {
		return ProductListResult{}, apperrors.Validation(apperrors.Detail{Field: "min_price", Code: "min"})
	}
	if in.MaxPrice != nil && *in.MaxPrice < 0 {
		return ProductListResult{}, apperrors.Validation(apperrors.Detail{Field: "max_price", Code: "min"})
	}
	if in.MinPrice != nil && in.MaxPrice != nil && *in.MinPrice > *in.MaxPrice {
		return ProductListResult{}, apperrors.Validation(apperrors.Detail{Field: "min_price", Code: "max"})
	}

	category := strings.TrimSpace(in.Category)
	if category != "" {
		normalized, err := domain.NormalizeSlug(category)
		if err != nil {
			return ProductListResult{}, apperrors.NotFound("Category not found")
		}
		category = normalized
	}

	var cursor ports.ProductCursor
	if strings.TrimSpace(in.Cursor) != "" {
		decoded, err := decodeProductCursor(in.Cursor, sort)
		if err != nil {
			return ProductListResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		cursor = decoded
	}

	limit := normalizedLimit(in.Limit)
	filter := ports.ProductListFilter{
		Public:       in.Public,
		Status:       status,
		CategorySlug: category,
		Query:        query,
		MinPrice:     in.MinPrice,
		MaxPrice:     in.MaxPrice,
		Available:    in.Available,
		Featured:     in.Featured,
		Sort:         sort,
		Now:          s.clock.Now().UTC(),
		Limit:        limit + 1,
		Cursor:       cursor,
	}

	products, err := s.store.Products().List(ctx, filter)
	if err != nil {
		return ProductListResult{}, mapProductStoreError(err)
	}
	result := ProductListResult{Products: products}
	if len(products) > limit {
		result.Products = products[:limit]
		next, err := nextProductCursor(result.Products, sort, in.Public)
		if err != nil {
			return ProductListResult{}, apperrors.Internal(err)
		}
		result.NextCursor = next
	}
	return result, nil
}

func (s *Service) GetPublicProduct(ctx context.Context, slug string) (domain.Product, error) {
	normalized, err := domain.NormalizeSlug(slug)
	if err != nil {
		return domain.Product{}, apperrors.NotFound("Product not found")
	}
	product, err := s.store.Products().GetPublished(ctx, normalized, s.clock.Now().UTC())
	if err != nil {
		return domain.Product{}, mapProductStoreError(err)
	}
	return product, nil
}

func (s *Service) validateCategoryIDs(ctx context.Context, store ports.Store, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	exists, err := store.Categories().ExistsAll(ctx, ids)
	if err != nil {
		return err
	}
	if !exists {
		return ports.ErrCategoryNotFound
	}
	return nil
}

func mergeProductVariants(current domain.Product, draft domain.ProductDraft, archiveMissing bool, now time.Time) ([]domain.Variant, error) {
	existing := make(map[uuid.UUID]domain.Variant, len(current.Variants))
	for _, variant := range current.Variants {
		existing[variant.ID] = variant
	}

	result := make([]domain.Variant, 0, len(current.Variants)+len(draft.Variants))
	seen := make(map[uuid.UUID]struct{}, len(draft.Variants))
	for _, variantDraft := range draft.Variants {
		if variantDraft.ID == nil {
			variantID, err := uuid.NewV7()
			if err != nil {
				return nil, err
			}
			result = append(result, domain.Variant{
				ID:              variantID,
				ProductID:       current.ID,
				SKU:             variantDraft.SKU,
				Title:           variantDraft.Title,
				OptionValues:    variantDraft.OptionValues,
				PriceAmount:     variantDraft.PriceAmount,
				CompareAtAmount: variantDraft.CompareAtAmount,
				Available:       variantDraft.Available,
				Position:        variantDraft.Position,
				CreatedAt:       now,
				UpdatedAt:       now,
			})
			continue
		}

		id := *variantDraft.ID
		stored, ok := existing[id]
		if !ok {
			return nil, ports.ErrVariantNotFound
		}
		if _, duplicate := seen[id]; duplicate {
			return nil, ports.ErrVariantNotFound
		}
		seen[id] = struct{}{}
		stored.SKU = variantDraft.SKU
		stored.Title = variantDraft.Title
		stored.OptionValues = variantDraft.OptionValues
		stored.PriceAmount = variantDraft.PriceAmount
		stored.CompareAtAmount = variantDraft.CompareAtAmount
		stored.Available = variantDraft.Available
		stored.Position = variantDraft.Position
		stored.ArchivedAt = nil
		stored.UpdatedAt = now
		result = append(result, stored)
	}

	missing := false
	for _, variant := range current.Variants {
		if _, ok := seen[variant.ID]; ok {
			continue
		}
		if variant.ArchivedAt != nil {
			result = append(result, variant)
			continue
		}
		if !archiveMissing {
			missing = true
			continue
		}
		archivedAt := now
		variant.ArchivedAt = &archivedAt
		variant.UpdatedAt = now
		result = append(result, variant)
	}
	if missing {
		return nil, ports.ErrVariantsMissing
	}
	return result, nil
}

func activeVariantCount(variants []domain.Variant) int {
	count := 0
	for _, variant := range variants {
		if variant.ArchivedAt == nil {
			count++
		}
	}
	return count
}

func normalizedLimit(limit int) int {
	if limit <= 0 {
		return DefaultListLimit
	}
	if limit > MaxListLimit {
		return MaxListLimit
	}
	return limit
}

func (s *Service) auditProduct(ctx context.Context, action string, actorID, productID uuid.UUID, version int64) {
	s.auditor.Record(ctx, ports.AuditEvent{
		Action:    action,
		Outcome:   ports.AuditOutcomeSuccess,
		ActorID:   actorID,
		ProductID: productID,
		Version:   version,
	})
}
