package httpapi

import (
	"time"

	"github.com/Night565/backend_kit/modules/cart/internal/application"
)

type addRequest struct {
	VariantID string `json:"variant_id" validate:"required"`
	Quantity  int    `json:"quantity" validate:"required,gt=0"`
}

type updateRequest struct {
	Quantity int `json:"quantity" validate:"required,gt=0"`
}

type cartResponse struct {
	ID                   *string        `json:"id,omitempty"`
	Currency             string         `json:"currency"`
	Version              int64          `json:"version"`
	Items                []lineResponse `json:"items"`
	ItemCount            int            `json:"item_count"`
	TotalQuantity        int            `json:"total_quantity"`
	UnavailableItemCount int            `json:"unavailable_item_count"`
	SubtotalAmount       int64          `json:"subtotal_amount"`
	UpdatedAt            *time.Time     `json:"updated_at,omitempty"`
	ExpiresAt            *time.Time     `json:"expires_at,omitempty"`
}

type lineResponse struct {
	ID                   string    `json:"id"`
	VariantID            string    `json:"variant_id"`
	ProductID            string    `json:"product_id"`
	ProductSlug          string    `json:"product_slug"`
	ProductTitle         string    `json:"product_title"`
	VariantTitle         string    `json:"variant_title"`
	SKU                  string    `json:"sku"`
	CoverAssetID         *string   `json:"cover_asset_id,omitempty"`
	Quantity             int       `json:"quantity"`
	UnitPriceAmount      int64     `json:"unit_price_amount"`
	AddedUnitPriceAmount int64     `json:"added_unit_price_amount"`
	CompareAtAmount      *int64    `json:"compare_at_amount,omitempty"`
	LineTotalAmount      int64     `json:"line_total_amount"`
	Available            bool      `json:"available"`
	PriceChanged         bool      `json:"price_changed"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

func viewToResponse(view application.View) cartResponse {
	response := cartResponse{
		Currency:             view.Currency,
		Version:              view.Version,
		Items:                make([]lineResponse, 0, len(view.Items)),
		ItemCount:            view.ItemCount,
		TotalQuantity:        view.TotalQuantity,
		UnavailableItemCount: view.UnavailableItemCount,
		SubtotalAmount:       view.SubtotalAmount,
		UpdatedAt:            view.UpdatedAt,
		ExpiresAt:            view.ExpiresAt,
	}
	if view.ID != nil {
		id := view.ID.String()
		response.ID = &id
	}
	for _, item := range view.Items {
		line := lineResponse{
			ID:                   item.ID.String(),
			VariantID:            item.VariantID.String(),
			ProductID:            item.ProductID.String(),
			ProductSlug:          item.ProductSlug,
			ProductTitle:         item.ProductTitle,
			VariantTitle:         item.VariantTitle,
			SKU:                  item.SKU,
			Quantity:             item.Quantity,
			UnitPriceAmount:      item.UnitPriceAmount,
			AddedUnitPriceAmount: item.AddedUnitPriceAmount,
			CompareAtAmount:      item.CompareAtAmount,
			LineTotalAmount:      item.LineTotalAmount,
			Available:            item.Available,
			PriceChanged:         item.PriceChanged,
			CreatedAt:            item.CreatedAt,
			UpdatedAt:            item.UpdatedAt,
		}
		if item.CoverAssetID != nil {
			cover := item.CoverAssetID.String()
			line.CoverAssetID = &cover
		}
		response.Items = append(response.Items, line)
	}
	return response
}
