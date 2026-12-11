package httpapi

import (
	"time"

	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

type assetResponse struct {
	ID           string            `json:"id"`
	OwnerID      string            `json:"owner_id"`
	Visibility   string            `json:"visibility"`
	MIME         string            `json:"mime"`
	SizeBytes    int64             `json:"size_bytes"`
	Width        int               `json:"width"`
	Height       int               `json:"height"`
	OriginalName string            `json:"original_name"`
	Alt          string            `json:"alt"`
	Title        string            `json:"title"`
	Version      int64             `json:"version"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	Variants     []variantResponse `json:"variants"`
}

type variantResponse struct {
	Name      string `json:"name"`
	MIME      string `json:"mime"`
	SizeBytes int64  `json:"size_bytes"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	URL       string `json:"url"`
}

type listResponse struct {
	Assets []assetResponse `json:"assets"`
}

type updateAssetRequest struct {
	Alt        *string `json:"alt"`
	Title      *string `json:"title"`
	Visibility *string `json:"visibility"`
}

func (h *Handler) assetToResponse(asset domain.Asset) assetResponse {
	response := assetResponse{
		ID:           asset.ID.String(),
		OwnerID:      asset.OwnerID.String(),
		Visibility:   asset.Visibility.String(),
		MIME:         asset.MIME,
		SizeBytes:    asset.SizeBytes,
		Width:        asset.Width,
		Height:       asset.Height,
		OriginalName: asset.OriginalName,
		Alt:          asset.Alt,
		Title:        asset.Title,
		Version:      asset.Version,
		CreatedAt:    asset.CreatedAt,
		UpdatedAt:    asset.UpdatedAt,
		Variants:     make([]variantResponse, 0, len(asset.Variants)),
	}
	for _, variant := range asset.Variants {
		response.Variants = append(response.Variants, variantResponse{
			Name:      variant.Name,
			MIME:      variant.MIME,
			SizeBytes: variant.SizeBytes,
			Width:     variant.Width,
			Height:    variant.Height,
			URL:       h.fileURL(asset.ID, variant.Name),
		})
	}
	return response
}
