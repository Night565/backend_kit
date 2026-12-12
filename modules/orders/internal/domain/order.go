package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Item struct {
	ID              uuid.UUID
	OrderID         uuid.UUID
	VariantID       uuid.UUID
	ProductID       uuid.UUID
	ProductSlug     string
	ProductTitle    string
	VariantTitle    string
	SKU             string
	CoverAssetID    *uuid.UUID
	Quantity        int
	UnitPriceAmount int64
	CompareAtAmount *int64
	LineTotalAmount int64
	CreatedAt       time.Time
}

type Totals struct {
	SubtotalAmount int64
	DeliveryAmount int64
	DiscountAmount int64
	TaxAmount      int64
	TotalAmount    int64
}

type Order struct {
	ID               uuid.UUID
	Number           string
	UserID           *uuid.UUID
	CartID           *uuid.UUID
	CartVersion      *int64
	Status           Status
	PaymentStatus    PaymentStatus
	Currency         string
	Customer         Customer
	Shipping         Shipping
	Comment          string
	Items            []Item
	Totals           Totals
	PaymentReference *string
	RefundReference  *string
	PaidAt           *time.Time
	RefundedAt       *time.Time
	PlacedAt         time.Time
	ConfirmedAt      *time.Time
	ProcessingAt     *time.Time
	ShippedAt        *time.Time
	CompletedAt      *time.Time
	CancelledAt      *time.Time
	CancelReason     string
	Version          int64
	CreatedAt        time.Time
	UpdatedAt        time.Time

	ItemCount     int
	TotalQuantity int
	History       []HistoryEntry
}

type HistoryEntry struct {
	ID                uuid.UUID
	OrderID           uuid.UUID
	EventType         string
	FromStatus        *Status
	ToStatus          *Status
	FromPaymentStatus *PaymentStatus
	ToPaymentStatus   *PaymentStatus
	ActorType         string
	ActorID           *uuid.UUID
	Comment           string
	CreatedAt         time.Time
}

func CalculateTotals(items []Item, delivery, discount, tax int64) (Totals, error) {
	if len(items) == 0 {
		return Totals{}, &FieldError{Field: "items", Code: "empty"}
	}
	if len(items) > MaxItems {
		return Totals{}, &FieldError{Field: "items", Code: "max"}
	}
	var subtotal int64
	for index, item := range items {
		if err := ValidateItem(item, index); err != nil {
			return Totals{}, err
		}
		subtotal += item.LineTotalAmount
	}
	if delivery < 0 {
		return Totals{}, &FieldError{Field: "delivery_amount", Code: "min"}
	}
	if discount < 0 || discount > subtotal {
		return Totals{}, &FieldError{Field: "discount_amount", Code: "range"}
	}
	if tax < 0 {
		return Totals{}, &FieldError{Field: "tax_amount", Code: "min"}
	}
	total := subtotal + delivery - discount + tax
	if total < 0 {
		return Totals{}, &FieldError{Field: "total_amount", Code: "min"}
	}
	return Totals{
		SubtotalAmount: subtotal,
		DeliveryAmount: delivery,
		DiscountAmount: discount,
		TaxAmount:      tax,
		TotalAmount:    total,
	}, nil
}

func ValidateItem(item Item, index int) error {
	prefix := fmt.Sprintf("items[%d]", index)
	if item.VariantID == uuid.Nil {
		return &FieldError{Field: prefix + ".variant_id", Code: "required"}
	}
	if item.ProductID == uuid.Nil {
		return &FieldError{Field: prefix + ".product_id", Code: "required"}
	}
	if err := ValidateItemSnapshot(item); err != nil {
		return err
	}
	if item.Quantity < 1 {
		return &FieldError{Field: prefix + ".quantity", Code: "min"}
	}
	if item.Quantity > MaxQuantityPerLine {
		return &FieldError{Field: prefix + ".quantity", Code: "max"}
	}
	if item.UnitPriceAmount < 0 {
		return &FieldError{Field: prefix + ".unit_price_amount", Code: "min"}
	}
	if item.LineTotalAmount != item.UnitPriceAmount*int64(item.Quantity) {
		return &FieldError{Field: prefix + ".line_total_amount", Code: "invalid"}
	}
	return nil
}

func ValidateItemSnapshot(item Item) error {
	if err := validateRequiredLength(item.ProductSlug, 1, 100, "product_slug"); err != nil {
		return err
	}
	if err := validateRequiredLength(item.ProductTitle, 1, 200, "product_title"); err != nil {
		return err
	}
	if len(item.VariantTitle) > 100 {
		return &FieldError{Field: "variant_title", Code: "max"}
	}
	if err := validateRequiredLength(item.SKU, 1, 64, "sku"); err != nil {
		return err
	}
	return nil
}

func Validate(order Order) error {
	if order.ID == uuid.Nil {
		return &FieldError{Field: "id", Code: "required"}
	}
	if err := ValidateNumber(order.Number); err != nil {
		return err
	}
	if !order.Status.Valid() {
		return &FieldError{Field: "status", Code: "oneof"}
	}
	if !order.PaymentStatus.Valid() {
		return &FieldError{Field: "payment_status", Code: "oneof"}
	}
	if !currencyPattern.MatchString(order.Currency) {
		return &FieldError{Field: "currency", Code: "invalid"}
	}
	customer, err := NormalizeCustomer(order.Customer)
	if err != nil {
		return err
	}
	if customer != order.Customer {
		return &FieldError{Field: "customer", Code: "invalid"}
	}
	shipping, err := NormalizeShipping(order.Shipping)
	if err != nil {
		return err
	}
	if shipping != order.Shipping {
		return &FieldError{Field: "shipping", Code: "invalid"}
	}
	if len(order.Comment) > MaxCommentLength {
		return &FieldError{Field: "comment", Code: "max"}
	}
	totals, err := CalculateTotals(order.Items, order.Totals.DeliveryAmount, order.Totals.DiscountAmount, order.Totals.TaxAmount)
	if err != nil {
		return err
	}
	if totals != order.Totals {
		return &FieldError{Field: "totals", Code: "invalid"}
	}
	if order.Version < 1 {
		return &FieldError{Field: "version", Code: "min"}
	}
	return nil
}

func validateRequiredLength(value string, min, max int, field string) error {
	length := len(strings.TrimSpace(value))
	if length < min {
		return &FieldError{Field: field, Code: "required"}
	}
	if length > max {
		return &FieldError{Field: field, Code: "max"}
	}
	return nil
}
