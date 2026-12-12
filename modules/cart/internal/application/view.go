package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

type Line struct {
	ID                   uuid.UUID
	VariantID            uuid.UUID
	ProductID            uuid.UUID
	ProductSlug          string
	ProductTitle         string
	VariantTitle         string
	SKU                  string
	CoverAssetID         *uuid.UUID
	Quantity             int
	UnitPriceAmount      int64
	AddedUnitPriceAmount int64
	CompareAtAmount      *int64
	LineTotalAmount      int64
	Available            bool
	PriceChanged         bool
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type View struct {
	ID                   *uuid.UUID
	UserID               *uuid.UUID
	Currency             string
	Version              int64
	Items                []Line
	ItemCount            int
	TotalQuantity        int
	UnavailableItemCount int
	SubtotalAmount       int64
	UpdatedAt            *time.Time
	ExpiresAt            *time.Time
}

func emptyView(currency string) View {
	return View{Currency: currency, Items: []Line{}}
}

func snapshotView(cart *domain.Cart, items []domain.Item) View {
	if cart == nil {
		return emptyView(domain.DefaultCurrency)
	}
	cartID := cart.ID
	view := View{
		ID:        &cartID,
		UserID:    cart.UserID,
		Currency:  cart.Currency,
		Version:   cart.Version,
		Items:     make([]Line, 0, len(items)),
		UpdatedAt: &cart.UpdatedAt,
		ExpiresAt: cart.ExpiresAt,
	}
	for _, item := range items {
		line := Line{
			ID:                   item.ID,
			VariantID:            item.VariantID,
			ProductID:            item.ProductID,
			ProductSlug:          item.ProductSlug,
			ProductTitle:         item.ProductTitle,
			VariantTitle:         item.VariantTitle,
			SKU:                  item.SKU,
			CoverAssetID:         item.CoverAssetID,
			Quantity:             item.Quantity,
			UnitPriceAmount:      item.AddedUnitPriceAmount,
			AddedUnitPriceAmount: item.AddedUnitPriceAmount,
			LineTotalAmount:      item.AddedUnitPriceAmount * int64(item.Quantity),
			Available:            true,
			CreatedAt:            item.CreatedAt,
			UpdatedAt:            item.UpdatedAt,
		}
		view.Items = append(view.Items, line)
		view.ItemCount++
		view.TotalQuantity += item.Quantity
		view.SubtotalAmount += line.LineTotalAmount
	}
	return view
}

func (s *Service) mutationView(ctx context.Context, cart *domain.Cart, items []domain.Item) View {
	view, err := s.buildView(ctx, cart, items)
	if err == nil {
		return view
	}
	s.logger(ctx).Warn("cart catalog enrichment failed after commit", "error", err)
	return snapshotView(cart, items)
}

func (s *Service) buildView(ctx context.Context, cart *domain.Cart, items []domain.Item) (View, error) {
	if cart == nil {
		return emptyView(s.currency), nil
	}

	ids := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.VariantID)
	}
	variants, err := s.variants(ctx, ids)
	if err != nil {
		return View{}, err
	}

	cartID := cart.ID
	view := View{
		ID:        &cartID,
		UserID:    cart.UserID,
		Currency:  cart.Currency,
		Version:   cart.Version,
		Items:     make([]Line, 0, len(items)),
		UpdatedAt: &cart.UpdatedAt,
		ExpiresAt: cart.ExpiresAt,
	}

	var totals domain.Totals
	for _, item := range items {
		line := Line{
			ID:                   item.ID,
			VariantID:            item.VariantID,
			ProductID:            item.ProductID,
			ProductSlug:          item.ProductSlug,
			ProductTitle:         item.ProductTitle,
			VariantTitle:         item.VariantTitle,
			SKU:                  item.SKU,
			CoverAssetID:         item.CoverAssetID,
			Quantity:             item.Quantity,
			UnitPriceAmount:      item.AddedUnitPriceAmount,
			AddedUnitPriceAmount: item.AddedUnitPriceAmount,
			CreatedAt:            item.CreatedAt,
			UpdatedAt:            item.UpdatedAt,
		}

		if variant, ok := variants[item.VariantID]; ok {
			line.ProductID = variant.ProductID
			line.ProductSlug = variant.ProductSlug
			line.ProductTitle = variant.ProductTitle
			line.VariantTitle = variant.VariantTitle
			line.SKU = variant.SKU
			line.CoverAssetID = variant.CoverAssetID
			line.UnitPriceAmount = variant.PriceAmount
			line.CompareAtAmount = variant.CompareAtAmount
			line.Available = variant.Available && variant.Currency == cart.Currency
			line.PriceChanged = line.Available && variant.PriceAmount != item.AddedUnitPriceAmount
		}

		line.LineTotalAmount = line.UnitPriceAmount * int64(item.Quantity)
		view.Items = append(view.Items, line)

		totals.ItemCount++
		totals.TotalQuantity += item.Quantity
		if line.Available {
			totals.SubtotalAmount += line.LineTotalAmount
		} else {
			totals.UnavailableItemCount++
		}
	}

	view.ItemCount = totals.ItemCount
	view.TotalQuantity = totals.TotalQuantity
	view.UnavailableItemCount = totals.UnavailableItemCount
	view.SubtotalAmount = totals.SubtotalAmount
	return view, nil
}

func (s *Service) variants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ports.Variant, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]ports.Variant{}, nil
	}
	variants, err := s.catalog.Variants(ctx, ids)
	if err != nil {
		s.logger(ctx).Error("cart catalog lookup failed", "error", err)
		return nil, apperrors.Unavailable("Catalog is temporarily unavailable").WithCause(err)
	}
	result := make(map[uuid.UUID]ports.Variant, len(variants))
	for _, variant := range variants {
		result[variant.ID] = variant
	}
	return result, nil
}

func (s *Service) publishUpdated(ctx context.Context, view View) {
	if s.publisher == nil || view.ID == nil {
		return
	}
	s.publish(ctx, ports.UpdatedEvent{
		CartID:         *view.ID,
		UserID:         view.UserID,
		ItemCount:      view.ItemCount,
		TotalQuantity:  view.TotalQuantity,
		SubtotalAmount: view.SubtotalAmount,
		Currency:       view.Currency,
		At:             s.clock.Now().UTC(),
	})
}
