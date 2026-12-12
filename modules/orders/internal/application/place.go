package application

import (
	"context"
	stderrors "errors"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type PlaceInput struct {
	Identity            ports.CartIdentity
	ExpectedVersion     int64
	ExpectedTotalAmount *int64
	Customer            domain.Customer
	Shipping            domain.Shipping
	Comment             string
}

func (s *Service) Place(ctx context.Context, in PlaceInput) (domain.Order, error) {
	if in.ExpectedTotalAmount == nil {
		return domain.Order{}, apperrors.Validation(apperrors.Detail{Field: "expected_total_amount", Code: "required"})
	}
	if *in.ExpectedTotalAmount < 0 {
		return domain.Order{}, apperrors.Validation(apperrors.Detail{Field: "expected_total_amount", Code: "min"})
	}
	if in.ExpectedVersion <= 0 {
		return domain.Order{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	customer, err := domain.NormalizeCustomer(in.Customer)
	if err != nil {
		return domain.Order{}, validationError(err)
	}
	shipping, err := domain.NormalizeShipping(in.Shipping)
	if err != nil {
		return domain.Order{}, validationError(err)
	}
	comment, err := domain.NormalizeText(in.Comment, domain.MaxCommentLength, "comment")
	if err != nil {
		return domain.Order{}, validationError(err)
	}

	snapshot, err := s.cart.CheckoutSnapshot(ctx, in.Identity)
	if err != nil {
		return domain.Order{}, mapStoreError(err)
	}
	if snapshot.CartID == uuid.Nil || len(snapshot.Lines) == 0 {
		return domain.Order{}, apperrors.Validation(apperrors.Detail{Field: "items", Code: "empty"})
	}
	if snapshot.Version != in.ExpectedVersion {
		return domain.Order{}, apperrors.PreconditionFailed("Cart was changed by another request")
	}
	if snapshot.Currency != s.currency {
		return domain.Order{}, apperrors.Conflict("Cart currency is not supported")
	}

	variants, err := s.variants(ctx, snapshot.Lines)
	if err != nil {
		return domain.Order{}, err
	}

	now := s.clock.Now().UTC()
	orderID, err := uuid.NewV7()
	if err != nil {
		return domain.Order{}, apperrors.Internal(err)
	}
	items, err := s.buildItems(orderID, snapshot, variants, now)
	if err != nil {
		return domain.Order{}, err
	}
	totals, err := domain.CalculateTotals(items, s.deliveryFor(shipping.Method), 0, 0)
	if err != nil {
		return domain.Order{}, validationError(err)
	}
	if totals.TotalAmount != *in.ExpectedTotalAmount {
		return domain.Order{}, apperrors.Conflict("Order total has changed").
			WithDetails(apperrors.Detail{Field: "expected_total_amount", Code: "changed"})
	}

	number, err := domain.NewNumber(now)
	if err != nil {
		return domain.Order{}, apperrors.Internal(err)
	}
	cartID := snapshot.CartID
	cartVersion := snapshot.Version
	order := domain.Order{
		ID:            orderID,
		Number:        number,
		UserID:        snapshot.UserID,
		CartID:        &cartID,
		CartVersion:   &cartVersion,
		Status:        domain.StatusPending,
		PaymentStatus: domain.PaymentUnpaid,
		Currency:      snapshot.Currency,
		Customer:      customer,
		Shipping:      shipping,
		Comment:       comment,
		Items:         items,
		Totals:        totals,
		PlacedAt:      now,
		Version:       1,
		CreatedAt:     now,
		UpdatedAt:     now,
		ItemCount:     len(items),
	}
	for _, item := range items {
		order.TotalQuantity += item.Quantity
	}
	if err := domain.Validate(order); err != nil {
		return domain.Order{}, validationError(err)
	}

	var cartCheckout ports.CartCheckout
	var placed domain.HistoryEntry
	for attempt := 0; attempt < 3; attempt++ {
		placed, err = placedHistory(order, now)
		if err != nil {
			return domain.Order{}, apperrors.Internal(err)
		}
		err = s.store.InTx(ctx, func(ctx context.Context, tx database.DBTX, store ports.Store) error {
			var err error
			cartCheckout, err = s.cart.Checkout(ctx, tx, in.Identity, in.ExpectedVersion)
			if err != nil {
				return err
			}
			if !sameLines(snapshot.Lines, cartCheckout.Lines) {
				return apperrors.PreconditionFailed("Cart was changed by another request")
			}
			if err := store.Orders().Create(ctx, order); err != nil {
				return err
			}
			if err := store.Items().CreateMany(ctx, order.Items); err != nil {
				return err
			}
			return store.History().Create(ctx, placed)
		})
		if err == nil {
			break
		}
		if stderrors.Is(err, ports.ErrNumberConflict) {
			number, numberErr := domain.NewNumber(s.clock.Now().UTC())
			if numberErr != nil {
				return domain.Order{}, apperrors.Internal(numberErr)
			}
			order.Number = number
			continue
		}
		return domain.Order{}, mapStoreError(err)
	}
	if err != nil {
		return domain.Order{}, mapStoreError(err)
	}

	order.History = []domain.HistoryEntry{placed}
	s.publish(ctx, placedEvent(order))
	if cartCheckout.Event != nil {
		s.publish(ctx, cartCheckout.Event)
	}
	s.logger(ctx).Info("order placed",
		"order_id", order.ID,
		"number", order.Number,
		"item_count", order.ItemCount,
		"total_amount", order.Totals.TotalAmount,
	)
	return order, nil
}

func (s *Service) buildItems(orderID uuid.UUID, snapshot ports.CartSnapshot, variants map[uuid.UUID]ports.Variant, now time.Time) ([]domain.Item, error) {
	if len(snapshot.Lines) > s.maxItems {
		return nil, apperrors.Validation(apperrors.Detail{Field: "items", Code: "max"})
	}

	items := make([]domain.Item, 0, len(snapshot.Lines))
	details := make([]apperrors.Detail, 0)
	for index, line := range snapshot.Lines {
		variant, found := variants[line.VariantID]
		if !found {
			details = append(details, apperrors.Detail{Field: itemField(index, "variant_id"), Code: "not_found"})
			continue
		}
		if !variant.Available {
			details = append(details, apperrors.Detail{Field: itemField(index, "variant_id"), Code: "unavailable"})
			continue
		}
		if variant.Currency != snapshot.Currency {
			details = append(details, apperrors.Detail{Field: itemField(index, "variant_id"), Code: "currency"})
			continue
		}

		id, err := uuid.NewV7()
		if err != nil {
			return nil, apperrors.Internal(err)
		}
		items = append(items, domain.Item{
			ID:              id,
			OrderID:         orderID,
			VariantID:       variant.ID,
			ProductID:       variant.ProductID,
			ProductSlug:     variant.ProductSlug,
			ProductTitle:    variant.ProductTitle,
			VariantTitle:    variant.VariantTitle,
			SKU:             variant.SKU,
			CoverAssetID:    variant.CoverAssetID,
			Quantity:        line.Quantity,
			UnitPriceAmount: variant.PriceAmount,
			CompareAtAmount: variant.CompareAtAmount,
			LineTotalAmount: variant.PriceAmount * int64(line.Quantity),
			CreatedAt:       now,
		})
	}
	if len(details) > 0 {
		return nil, apperrors.Conflict("Some items are not available for checkout").WithDetails(details...)
	}
	if len(items) == 0 {
		return nil, apperrors.Validation(apperrors.Detail{Field: "items", Code: "empty"})
	}
	return items, nil
}

func sameLines(expected []ports.CartLine, actual []ports.CartLine) bool {
	if len(expected) != len(actual) {
		return false
	}
	quantities := make(map[uuid.UUID]int, len(expected))
	for _, line := range expected {
		quantities[line.VariantID] = line.Quantity
	}
	for _, line := range actual {
		if quantities[line.VariantID] != line.Quantity {
			return false
		}
	}
	return true
}

func itemField(index int, field string) string {
	return "items[" + strconv.Itoa(index) + "]." + field
}

func placedHistory(order domain.Order, now time.Time) (domain.HistoryEntry, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return domain.HistoryEntry{}, err
	}
	status := order.Status
	return domain.HistoryEntry{
		ID:        id,
		OrderID:   order.ID,
		EventType: "placed",
		ToStatus:  &status,
		ActorType: "customer",
		ActorID:   order.UserID,
		CreatedAt: now,
	}, nil
}
