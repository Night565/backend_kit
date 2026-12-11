package application

import (
	"context"
	"encoding/base64"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

const (
	DefaultListLimit = 20
	MaxListLimit     = 100
)

type ListInput struct {
	ActorID    uuid.UUID
	All        bool
	Visibility string
	Limit      int
	Cursor     string
}

type ListResult struct {
	Assets     []domain.Asset
	NextCursor string
}

func (s *Service) List(ctx context.Context, in ListInput) (ListResult, error) {
	if in.ActorID == uuid.Nil {
		return ListResult{}, apperrors.Unauthorized("Authentication required")
	}
	if in.Limit <= 0 {
		in.Limit = DefaultListLimit
	}
	if in.Limit > MaxListLimit {
		in.Limit = MaxListLimit
	}

	filter := ports.ListFilter{Limit: in.Limit + 1}
	if !in.All {
		ownerID := in.ActorID
		filter.OwnerID = &ownerID
	}
	if in.Visibility != "" {
		visibility, err := domain.ParseVisibility(in.Visibility)
		if err != nil {
			return ListResult{}, visibilityValidation(err)
		}
		filter.Visibility = visibility
	}
	if in.Cursor != "" {
		cursor, err := decodeCursor(in.Cursor)
		if err != nil {
			return ListResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	assets, err := s.store.Assets().List(ctx, filter)
	if err != nil {
		return ListResult{}, mapStoreError(err)
	}

	result := ListResult{Assets: assets}
	if len(assets) > in.Limit {
		result.Assets = assets[:in.Limit]
		result.NextCursor = encodeCursor(result.Assets[len(result.Assets)-1].ID)
	}
	return result, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Asset, error) {
	asset, err := s.store.Assets().Get(ctx, id)
	if err != nil {
		return domain.Asset{}, mapStoreError(err)
	}
	return asset, nil
}

func encodeCursor(id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(id.String()))
}

func decodeCursor(value string) (uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.Parse(string(raw))
}
