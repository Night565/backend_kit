package application

import (
	"context"
	stderrors "errors"
	"strings"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type CreateCategoryInput struct {
	ActorID uuid.UUID
	Draft   domain.CategoryDraft
}

func (s *Service) CreateCategory(ctx context.Context, in CreateCategoryInput) (domain.Category, error) {
	if in.ActorID == uuid.Nil {
		return domain.Category{}, apperrors.Unauthorized("Authentication required")
	}

	draft, err := domain.NormalizeCategoryDraft(in.Draft)
	if err != nil {
		return domain.Category{}, validationError(err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return domain.Category{}, apperrors.Internal(err)
	}
	now := s.clock.Now().UTC()
	category := domain.Category{
		ID:        id,
		Status:    draft.Status,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	category.ApplyDraft(draft)

	var created domain.Category
	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		if err := store.LockCategories(ctx); err != nil {
			return err
		}
		if err := s.validateCategoryParent(ctx, store, id, draft.ParentID); err != nil {
			return err
		}
		var insertErr error
		created, insertErr = store.Categories().Insert(ctx, category)
		return insertErr
	})
	if err != nil {
		return domain.Category{}, mapCategoryStoreError(err)
	}

	s.auditCategory(ctx, ports.ActionCategoryCreated, in.ActorID, created.ID, created.Version)
	return created, nil
}

type UpdateCategoryInput struct {
	ActorID         uuid.UUID
	CategoryID      uuid.UUID
	ExpectedVersion int64
	Draft           domain.CategoryDraft
}

func (s *Service) UpdateCategory(ctx context.Context, in UpdateCategoryInput) (domain.Category, error) {
	if in.ActorID == uuid.Nil {
		return domain.Category{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Category{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	draft, err := domain.NormalizeCategoryDraft(in.Draft)
	if err != nil {
		return domain.Category{}, validationError(err)
	}
	now := s.clock.Now().UTC()

	var (
		updated domain.Category
		oldSlug string
	)
	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		if err := store.LockCategories(ctx); err != nil {
			return err
		}
		current, err := store.Categories().GetForUpdate(ctx, in.CategoryID)
		if err != nil {
			return err
		}
		if current.Status == domain.CategoryStatusArchived {
			return apperrors.Conflict("Archived category cannot be edited")
		}
		if draft.ParentID != nil {
			if err := s.validateCategoryParent(ctx, store, in.CategoryID, draft.ParentID); err != nil {
				return err
			}
			descendant, err := store.Categories().IsDescendant(ctx, in.CategoryID, *draft.ParentID)
			if err != nil {
				return err
			}
			if descendant {
				return &domain.FieldError{Field: "parent_id", Code: "invalid"}
			}
		} else if err := domain.ValidateCategoryMove(in.CategoryID, nil, 1, s.maxCategoryDepth); err != nil {
			return err
		}

		oldSlug = current.Slug
		current.ApplyDraft(draft)
		current.UpdatedAt = now
		updated, err = store.Categories().Update(ctx, current, in.ExpectedVersion)
		return err
	})
	if err != nil {
		return domain.Category{}, mapCategoryStoreError(err)
	}

	s.auditCategory(ctx, ports.ActionCategoryUpdated, in.ActorID, updated.ID, updated.Version)
	if oldSlug != updated.Slug {
		s.publish(ctx, ports.CategorySlugChangedEvent{
			CategoryID: updated.ID,
			OldSlug:    oldSlug,
			NewSlug:    updated.Slug,
			Version:    updated.Version,
			At:         updated.UpdatedAt,
			ActorID:    in.ActorID,
		})
	}
	return updated, nil
}

func (s *Service) GetCategory(ctx context.Context, id uuid.UUID) (domain.Category, error) {
	category, err := s.store.Categories().Get(ctx, id)
	if err != nil {
		return domain.Category{}, mapCategoryStoreError(err)
	}
	return category, nil
}

type ListCategoriesInput struct {
	Status string
}

func (s *Service) ListCategories(ctx context.Context, in ListCategoriesInput) ([]domain.Category, error) {
	filter := ports.CategoryListFilter{}
	if strings.TrimSpace(in.Status) != "" {
		status, err := domain.ParseCategoryStatus(in.Status)
		if err != nil {
			return nil, validationError(err)
		}
		filter.Status = &status
	}
	categories, err := s.store.Categories().List(ctx, filter)
	if err != nil {
		return nil, mapCategoryStoreError(err)
	}
	return categories, nil
}

type ArchiveCategoryInput struct {
	ActorID         uuid.UUID
	CategoryID      uuid.UUID
	ExpectedVersion int64
}

func (s *Service) ArchiveCategory(ctx context.Context, in ArchiveCategoryInput) error {
	if in.ActorID == uuid.Nil {
		return apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return apperrors.PreconditionFailed("If-Match header is required")
	}
	now := s.clock.Now().UTC()

	var archived domain.Category
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		if err := store.LockCategories(ctx); err != nil {
			return err
		}
		current, err := store.Categories().GetForUpdate(ctx, in.CategoryID)
		if err != nil {
			return err
		}
		if current.Status == domain.CategoryStatusArchived {
			archived = current
			return nil
		}
		archived, err = store.Categories().Archive(ctx, in.CategoryID, in.ExpectedVersion, now)
		return err
	})
	if err != nil {
		return mapCategoryStoreError(err)
	}

	s.auditCategory(ctx, ports.ActionCategoryArchived, in.ActorID, archived.ID, archived.Version)
	return nil
}

type UnarchiveCategoryInput struct {
	ActorID         uuid.UUID
	CategoryID      uuid.UUID
	ExpectedVersion int64
}

func (s *Service) UnarchiveCategory(ctx context.Context, in UnarchiveCategoryInput) (domain.Category, error) {
	if in.ActorID == uuid.Nil {
		return domain.Category{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Category{}, apperrors.PreconditionFailed("If-Match header is required")
	}
	now := s.clock.Now().UTC()

	var updated domain.Category
	err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		if err := store.LockCategories(ctx); err != nil {
			return err
		}
		current, err := store.Categories().GetForUpdate(ctx, in.CategoryID)
		if err != nil {
			return err
		}
		if current.Status != domain.CategoryStatusArchived {
			return apperrors.Conflict("Category is not archived")
		}
		updated, err = store.Categories().Unarchive(ctx, in.CategoryID, in.ExpectedVersion, now)
		return err
	})
	if err != nil {
		return domain.Category{}, mapCategoryStoreError(err)
	}

	s.auditCategory(ctx, ports.ActionCategoryUnarchived, in.ActorID, updated.ID, updated.Version)
	return updated, nil
}

func (s *Service) PublicCategoryTree(ctx context.Context) ([]ports.CategoryNode, error) {
	tree, err := s.store.Categories().PublicTree(ctx)
	if err != nil {
		return nil, mapCategoryStoreError(err)
	}
	return tree, nil
}

func (s *Service) GetPublicCategory(ctx context.Context, slug string) (ports.PublicCategory, error) {
	normalized, err := domain.NormalizeSlug(slug)
	if err != nil {
		return ports.PublicCategory{}, apperrors.NotFound("Category not found")
	}
	category, err := s.store.Categories().GetPublic(ctx, normalized)
	if err != nil {
		return ports.PublicCategory{}, mapCategoryStoreError(err)
	}
	return category, nil
}

func (s *Service) validateCategoryParent(ctx context.Context, store ports.Store, categoryID uuid.UUID, parentID *uuid.UUID) error {
	if parentID == nil {
		return domain.ValidateCategoryMove(categoryID, nil, 1, s.maxCategoryDepth)
	}
	if _, err := store.Categories().Get(ctx, *parentID); err != nil {
		if stderrors.Is(err, ports.ErrNotFound) {
			return &domain.FieldError{Field: "parent_id", Code: "invalid"}
		}
		return err
	}
	depth, err := store.Categories().Depth(ctx, parentID)
	if err != nil {
		return err
	}
	return domain.ValidateCategoryMove(categoryID, parentID, depth+1, s.maxCategoryDepth)
}

func (s *Service) auditCategory(ctx context.Context, action string, actorID, categoryID uuid.UUID, version int64) {
	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     action,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    actorID,
		CategoryID: categoryID,
		Version:    version,
	})
}
