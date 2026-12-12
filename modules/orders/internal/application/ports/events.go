package ports

import (
	"time"

	"github.com/google/uuid"
)

const (
	EventPlaced         = "orders.order.placed"
	EventStatusChanged  = "orders.order.status_changed"
	EventPaymentChanged = "orders.order.payment_changed"
)

type EventCustomer struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

type EventAddress struct {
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

type EventItem struct {
	VariantID       uuid.UUID  `json:"variant_id"`
	ProductID       uuid.UUID  `json:"product_id"`
	ProductSlug     string     `json:"product_slug"`
	ProductTitle    string     `json:"product_title"`
	VariantTitle    string     `json:"variant_title"`
	SKU             string     `json:"sku"`
	CoverAssetID    *uuid.UUID `json:"cover_asset_id,omitempty"`
	Quantity        int        `json:"quantity"`
	UnitPriceAmount int64      `json:"unit_price_amount"`
	LineTotalAmount int64      `json:"line_total_amount"`
}

type PlacedEvent struct {
	OrderID        uuid.UUID     `json:"order_id"`
	Number         string        `json:"number"`
	UserID         *uuid.UUID    `json:"user_id,omitempty"`
	Status         string        `json:"status"`
	PaymentStatus  string        `json:"payment_status"`
	Currency       string        `json:"currency"`
	Customer       EventCustomer `json:"customer"`
	Shipping       EventAddress  `json:"shipping"`
	Comment        string        `json:"comment,omitempty"`
	Items          []EventItem   `json:"items"`
	ItemCount      int           `json:"item_count"`
	TotalQuantity  int           `json:"total_quantity"`
	SubtotalAmount int64         `json:"subtotal_amount"`
	DeliveryAmount int64         `json:"delivery_amount"`
	DiscountAmount int64         `json:"discount_amount"`
	TaxAmount      int64         `json:"tax_amount"`
	TotalAmount    int64         `json:"total_amount"`
	PlacedAt       time.Time     `json:"placed_at"`
}

func (PlacedEvent) EventName() string { return EventPlaced }

type StatusChangedEvent struct {
	OrderID       uuid.UUID     `json:"order_id"`
	Number        string        `json:"number"`
	UserID        *uuid.UUID    `json:"user_id,omitempty"`
	FromStatus    string        `json:"from_status"`
	ToStatus      string        `json:"to_status"`
	PaymentStatus string        `json:"payment_status"`
	Currency      string        `json:"currency"`
	Customer      EventCustomer `json:"customer"`
	TotalAmount   int64         `json:"total_amount"`
	Comment       string        `json:"comment,omitempty"`
	At            time.Time     `json:"at"`
}

func (StatusChangedEvent) EventName() string { return EventStatusChanged }

type PaymentChangedEvent struct {
	OrderID          uuid.UUID     `json:"order_id"`
	Number           string        `json:"number"`
	UserID           *uuid.UUID    `json:"user_id,omitempty"`
	FromStatus       string        `json:"from_payment_status"`
	ToStatus         string        `json:"to_payment_status"`
	OrderStatus      string        `json:"order_status"`
	Currency         string        `json:"currency"`
	Customer         EventCustomer `json:"customer"`
	TotalAmount      int64         `json:"total_amount"`
	PaymentReference string        `json:"payment_reference,omitempty"`
	At               time.Time     `json:"at"`
}

func (PaymentChangedEvent) EventName() string { return EventPaymentChanged }
