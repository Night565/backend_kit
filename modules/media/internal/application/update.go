package application

import (
	"context"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

type UpdateInput struct {
	ActorID         uuid.UUID
	CanManageAll    bool
	AssetID         uuid.UUID
	ExpectedVersion int64
	Alt             *string
	Title           *string
	Visibility      *string
}

func (s *Service) Update(ctx context.Context, in UpdateInput) (domain.Asset, error) {
	if in.ActorID == uuid.Nil {
		return domain.Asset{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Asset{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	asset, err := s.store.Assets().Get(ctx, in.AssetID)
	if err != nil {
		return domain.Asset{}, mapStoreError(err)
	}
	if !asset.OwnedBy(in.ActorID) && !in.CanManageAll {
		return domain.Asset{}, apperrors.NotFound("Asset not found")
	}

	update := ports.MetadataUpdate{
		Alt:        asset.Alt,
		Title:      asset.Title,
		Visibility: asset.Visibility,
	}
	if in.Alt != nil {
		alt, err := domain.NormalizeAlt(*in.Alt)
		if err != nil {
			return domain.Asset{}, textValidation("alt", err)
		}
		update.Alt = alt
	}
	if in.Title != nil {
		title, err := domain.NormalizeTitle(*in.Title)
		if err != nil {
			return domain.Asset{}, textValidation("title", err)
		}
		update.Title = title
	}
	if in.Visibility != nil {
		visibility, err := domain.ParseVisibility(*in.Visibility)
		if err != nil {
			return domain.Asset{}, visibilityValidation(err)
		}
		update.Visibility = visibility
	}

	updated, err := s.store.Assets().UpdateMetadata(ctx, in.AssetID, in.ExpectedVersion, update, s.clock.Now())
	if err != nil {
		return domain.Asset{}, mapStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionAssetUpdated,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		AssetID:    updated.ID,
		Version:    updated.Version,
		Visibility: updated.Visibility.String(),
	})

	return updated, nil
}

type DeleteInput struct {
	ActorID      uuid.UUID
	CanManageAll bool
	AssetID      uuid.UUID
}

func (s *Service) Delete(ctx context.Context, in DeleteInput) error {
	if in.ActorID == uuid.Nil {
		return apperrors.Unauthorized("Authentication required")
	}

	asset, err := s.store.Assets().Get(ctx, in.AssetID)
	if err != nil {
		return mapStoreError(err)
	}
	if !asset.OwnedBy(in.ActorID) && !in.CanManageAll {
		return apperrors.NotFound("Asset not found")
	}

	deleted, err := s.store.Assets().SoftDelete(ctx, in.AssetID, s.clock.Now())
	if err != nil {
		return mapStoreError(err)
	}
	if !deleted {
		return apperrors.NotFound("Asset not found")
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionAssetDeleted,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		AssetID:    asset.ID,
		Version:    asset.Version,
		Visibility: asset.Visibility.String(),
	})
	return nil
}
