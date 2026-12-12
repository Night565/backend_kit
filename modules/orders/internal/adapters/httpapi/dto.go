package httpapi

import (
	"time"

	"github.com/Night565/backend_kit/modules/orders/internal/application"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type customerRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

type shippingRequest struct {
	Method        string `json:"method"`
	RecipientName string `json:"recipient_name"`
	Phone         string `json:"phone"`
	CountryCode   string `json:"country_code"`
	Region        string `json:"region"`
	City          string `json:"city"`
	PostalCode    string `json:"postal_code"`
	AddressLine1  string `json:"address_line1"`
	AddressLine2  string `json:"address_line2"`
	PickupPoint   string `json:"pickup_point"`
}

type quoteRequest struct {
	ShippingMethod string `json:"shipping_method" validate:"required"`
}

type checkoutRequest struct {
	Customer            customerRequest `json:"customer" validate:"required"`
	Shipping            shippingRequest `json:"shipping" validate:"required"`
	Comment             string          `json:"comment"`
	ExpectedTotalAmount *int64          `json:"expected_total_amount" validate:"required"`
}

type lookupRequest struct {
	Number string `json:"number" validate:"required"`
	Email  string `json:"email" validate:"required"`
}

type cancelRequest struct {
	Reason string `json:"reason"`
}

type adminUpdateRequest struct {
	Status           *string `json:"status"`
	PaymentStatus    *string `json:"payment_status"`
	PaymentReference *string `json:"payment_reference"`
	Comment          string  `json:"comment"`
}

type customerResponse struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

type shippingResponse struct {
	Method        string `json:"method"`
	RecipientName string `json:"recipient_name,omitempty"`
	Phone         string `json:"phone,omitempty"`
	CountryCode   string `json:"country_code,omitempty"`
	Region        string `json:"region,omitempty"`
	City          string `json:"city,omitempty"`
	PostalCode    string `json:"postal_code,omitempty"`
	AddressLine1  string `json:"address_line1,omitempty"`
	AddressLine2  string `json:"address_line2,omitempty"`
	PickupPoint   string `json:"pickup_point,omitempty"`
}

type itemResponse struct {
	ID              string  `json:"id"`
	VariantID       string  `json:"variant_id"`
	ProductID       string  `json:"product_id"`
	ProductSlug     string  `json:"product_slug"`
	ProductTitle    string  `json:"product_title"`
	VariantTitle    string  `json:"variant_title"`
	SKU             string  `json:"sku"`
	CoverAssetID    *string `json:"cover_asset_id,omitempty"`
	Quantity        int     `json:"quantity"`
	UnitPriceAmount int64   `json:"unit_price_amount"`
	CompareAtAmount *int64  `json:"compare_at_amount,omitempty"`
	LineTotalAmount int64   `json:"line_total_amount"`
}

type orderSummary struct {
	ID             string           `json:"id"`
	Number         string           `json:"number"`
	UserID         *string          `json:"user_id,omitempty"`
	Status         string           `json:"status"`
	PaymentStatus  string           `json:"payment_status"`
	Currency       string           `json:"currency"`
	Customer       customerResponse `json:"customer"`
	ShippingMethod string           `json:"shipping_method"`
	ItemCount      int              `json:"item_count"`
	TotalQuantity  int              `json:"total_quantity"`
	SubtotalAmount int64            `json:"subtotal_amount"`
	DeliveryAmount int64            `json:"delivery_amount"`
	DiscountAmount int64            `json:"discount_amount"`
	TaxAmount      int64            `json:"tax_amount"`
	TotalAmount    int64            `json:"total_amount"`
	Version        int64            `json:"version"`
	PlacedAt       time.Time        `json:"placed_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
	PaidAt         *time.Time       `json:"paid_at,omitempty"`
	RefundedAt     *time.Time       `json:"refunded_at,omitempty"`
	ConfirmedAt    *time.Time       `json:"confirmed_at,omitempty"`
	ProcessingAt   *time.Time       `json:"processing_at,omitempty"`
	ShippedAt      *time.Time       `json:"shipped_at,omitempty"`
	CompletedAt    *time.Time       `json:"completed_at,omitempty"`
	CancelledAt    *time.Time       `json:"cancelled_at,omitempty"`
	CancelReason   string           `json:"cancel_reason,omitempty"`
}

type orderResponse struct {
	orderSummary
	Shipping         shippingResponse  `json:"shipping"`
	Comment          string            `json:"comment,omitempty"`
	PaymentReference *string           `json:"payment_reference,omitempty"`
	RefundReference  *string           `json:"refund_reference,omitempty"`
	Items            []itemResponse    `json:"items"`
	History          []historyResponse `json:"history,omitempty"`
}

type historyResponse struct {
	ID                string    `json:"id"`
	EventType         string    `json:"event_type"`
	FromStatus        *string   `json:"from_status,omitempty"`
	ToStatus          *string   `json:"to_status,omitempty"`
	FromPaymentStatus *string   `json:"from_payment_status,omitempty"`
	ToPaymentStatus   *string   `json:"to_payment_status,omitempty"`
	ActorType         string    `json:"actor_type"`
	ActorID           *string   `json:"actor_id,omitempty"`
	Comment           string    `json:"comment,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

type quoteLineResponse struct {
	VariantID            string  `json:"variant_id"`
	ProductID            string  `json:"product_id"`
	ProductSlug          string  `json:"product_slug"`
	ProductTitle         string  `json:"product_title"`
	VariantTitle         string  `json:"variant_title"`
	SKU                  string  `json:"sku"`
	CoverAssetID         *string `json:"cover_asset_id,omitempty"`
	Quantity             int     `json:"quantity"`
	UnitPriceAmount      int64   `json:"unit_price_amount"`
	AddedUnitPriceAmount int64   `json:"added_unit_price_amount"`
	CompareAtAmount      *int64  `json:"compare_at_amount,omitempty"`
	LineTotalAmount      int64   `json:"line_total_amount"`
	Available            bool    `json:"available"`
	PriceChanged         bool    `json:"price_changed"`
}

type quoteResponse struct {
	CartID               string              `json:"cart_id"`
	CartVersion          int64               `json:"cart_version"`
	Currency             string              `json:"currency"`
	ShippingMethod       string              `json:"shipping_method"`
	Items                []quoteLineResponse `json:"items"`
	ItemCount            int                 `json:"item_count"`
	TotalQuantity        int                 `json:"total_quantity"`
	UnavailableItemCount int                 `json:"unavailable_item_count"`
	SubtotalAmount       int64               `json:"subtotal_amount"`
	DeliveryAmount       int64               `json:"delivery_amount"`
	TotalAmount          int64               `json:"total_amount"`
}

func orderToResponse(order domain.Order, admin bool) orderResponse {
	response := orderResponse{
		orderSummary: orderToSummary(order),
		Shipping: shippingResponse{
			Method:        order.Shipping.Method.String(),
			RecipientName: order.Shipping.RecipientName,
			Phone:         order.Shipping.Phone,
			CountryCode:   order.Shipping.CountryCode,
			Region:        order.Shipping.Region,
			City:          order.Shipping.City,
			PostalCode:    order.Shipping.PostalCode,
			AddressLine1:  order.Shipping.AddressLine1,
			AddressLine2:  order.Shipping.AddressLine2,
			PickupPoint:   order.Shipping.PickupPoint,
		},
		Comment: order.Comment,
		Items:   make([]itemResponse, 0, len(order.Items)),
	}
	if admin {
		response.PaymentReference = order.PaymentReference
		response.RefundReference = order.RefundReference
		response.History = make([]historyResponse, 0, len(order.History))
		for _, entry := range order.History {
			response.History = append(response.History, historyToResponse(entry))
		}
	}
	for _, item := range order.Items {
		line := itemResponse{
			ID:              item.ID.String(),
			VariantID:       item.VariantID.String(),
			ProductID:       item.ProductID.String(),
			ProductSlug:     item.ProductSlug,
			ProductTitle:    item.ProductTitle,
			VariantTitle:    item.VariantTitle,
			SKU:             item.SKU,
			Quantity:        item.Quantity,
			UnitPriceAmount: item.UnitPriceAmount,
			CompareAtAmount: item.CompareAtAmount,
			LineTotalAmount: item.LineTotalAmount,
		}
		if item.CoverAssetID != nil {
			value := item.CoverAssetID.String()
			line.CoverAssetID = &value
		}
		response.Items = append(response.Items, line)
	}
	return response
}

func orderToSummary(order domain.Order) orderSummary {
	summary := orderSummary{
		ID:             order.ID.String(),
		Number:         order.Number,
		Status:         order.Status.String(),
		PaymentStatus:  order.PaymentStatus.String(),
		Currency:       order.Currency,
		Customer:       customerResponse{Name: order.Customer.Name, Email: order.Customer.Email, Phone: order.Customer.Phone},
		ShippingMethod: order.Shipping.Method.String(),
		ItemCount:      order.ItemCount,
		TotalQuantity:  order.TotalQuantity,
		SubtotalAmount: order.Totals.SubtotalAmount,
		DeliveryAmount: order.Totals.DeliveryAmount,
		DiscountAmount: order.Totals.DiscountAmount,
		TaxAmount:      order.Totals.TaxAmount,
		TotalAmount:    order.Totals.TotalAmount,
		Version:        order.Version,
		PlacedAt:       order.PlacedAt,
		UpdatedAt:      order.UpdatedAt,
		PaidAt:         order.PaidAt,
		RefundedAt:     order.RefundedAt,
		ConfirmedAt:    order.ConfirmedAt,
		ProcessingAt:   order.ProcessingAt,
		ShippedAt:      order.ShippedAt,
		CompletedAt:    order.CompletedAt,
		CancelledAt:    order.CancelledAt,
		CancelReason:   order.CancelReason,
	}
	if order.UserID != nil {
		value := order.UserID.String()
		summary.UserID = &value
	}
	if summary.ItemCount == 0 && len(order.Items) > 0 {
		summary.ItemCount = len(order.Items)
		for _, item := range order.Items {
			summary.TotalQuantity += item.Quantity
		}
	}
	return summary
}

func historyToResponse(entry domain.HistoryEntry) historyResponse {
	response := historyResponse{
		ID:        entry.ID.String(),
		EventType: entry.EventType,
		ActorType: entry.ActorType,
		Comment:   entry.Comment,
		CreatedAt: entry.CreatedAt,
	}
	if entry.FromStatus != nil {
		value := entry.FromStatus.String()
		response.FromStatus = &value
	}
	if entry.ToStatus != nil {
		value := entry.ToStatus.String()
		response.ToStatus = &value
	}
	if entry.FromPaymentStatus != nil {
		value := entry.FromPaymentStatus.String()
		response.FromPaymentStatus = &value
	}
	if entry.ToPaymentStatus != nil {
		value := entry.ToPaymentStatus.String()
		response.ToPaymentStatus = &value
	}
	if entry.ActorID != nil {
		value := entry.ActorID.String()
		response.ActorID = &value
	}
	return response
}

func quoteToResponse(quote application.Quote) quoteResponse {
	response := quoteResponse{
		CartID:               quote.CartID.String(),
		CartVersion:          quote.CartVersion,
		Currency:             quote.Currency,
		ShippingMethod:       quote.ShippingMethod.String(),
		Items:                make([]quoteLineResponse, 0, len(quote.Items)),
		ItemCount:            quote.ItemCount,
		TotalQuantity:        quote.TotalQuantity,
		UnavailableItemCount: quote.UnavailableItemCount,
		SubtotalAmount:       quote.SubtotalAmount,
		DeliveryAmount:       quote.DeliveryAmount,
		TotalAmount:          quote.TotalAmount,
	}
	for _, item := range quote.Items {
		line := quoteLineResponse{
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
		}
		if item.CoverAssetID != nil {
			value := item.CoverAssetID.String()
			line.CoverAssetID = &value
		}
		response.Items = append(response.Items, line)
	}
	return response
}
