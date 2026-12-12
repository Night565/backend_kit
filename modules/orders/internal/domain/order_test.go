package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestStatusTransitions(t *testing.T) {
	allowed := map[Status][]Status{
		StatusPending:    {StatusConfirmed, StatusCancelled},
		StatusConfirmed:  {StatusProcessing, StatusCancelled},
		StatusProcessing: {StatusShipped, StatusCancelled},
		StatusShipped:    {StatusCompleted},
		StatusCompleted:  nil,
		StatusCancelled:  nil,
	}
	for from, targets := range allowed {
		for _, to := range targets {
			if !from.CanTransitionTo(to) {
				t.Errorf("%s -> %s must be allowed", from, to)
			}
		}
	}
	if StatusPending.CanTransitionTo(StatusShipped) {
		t.Fatal("pending -> shipped must be rejected")
	}
	if StatusCompleted.CanTransitionTo(StatusCancelled) {
		t.Fatal("completed -> cancelled must be rejected")
	}
}

func TestPaymentTransitions(t *testing.T) {
	if !PaymentUnpaid.CanTransitionTo(PaymentPaid) {
		t.Fatal("unpaid -> paid must be allowed")
	}
	if !PaymentPaid.CanTransitionTo(PaymentRefunded) {
		t.Fatal("paid -> refunded must be allowed")
	}
	if PaymentUnpaid.CanTransitionTo(PaymentRefunded) {
		t.Fatal("unpaid -> refunded must be rejected")
	}
}

func TestCalculateTotals(t *testing.T) {
	items := []Item{validItem()}
	totals, err := CalculateTotals(items, 500, 100, 0)
	if err != nil {
		t.Fatalf("CalculateTotals: %v", err)
	}
	if totals.SubtotalAmount != 399800 || totals.TotalAmount != 400200 {
		t.Fatalf("totals = %+v", totals)
	}

	if _, err := CalculateTotals(nil, 0, 0, 0); err == nil {
		t.Fatal("empty items must fail")
	}
	if _, err := CalculateTotals(items, -1, 0, 0); err == nil {
		t.Fatal("negative delivery must fail")
	}
	if _, err := CalculateTotals(items, 0, 399801, 0); err == nil {
		t.Fatal("discount above subtotal must fail")
	}
}

func TestNormalizeCustomerAndShipping(t *testing.T) {
	customer, err := NormalizeCustomer(Customer{
		Name:  " Alice ",
		Email: " ALICE@EXAMPLE.COM ",
		Phone: "+7 (999) 123-45-67",
	})
	if err != nil {
		t.Fatalf("NormalizeCustomer: %v", err)
	}
	if customer.Name != "Alice" || customer.Email != "alice@example.com" {
		t.Fatalf("customer = %+v", customer)
	}

	shipping, err := NormalizeShipping(Shipping{
		Method:        ShippingDelivery,
		RecipientName: "Alice",
		Phone:         "+7 999 123-45-67",
		CountryCode:   "ru",
		Region:        "Moscow",
		City:          "Moscow",
		PostalCode:    "101000",
		AddressLine1:  "Tverskaya 1",
	})
	if err != nil {
		t.Fatalf("NormalizeShipping: %v", err)
	}
	if shipping.CountryCode != "RU" {
		t.Fatalf("country = %q", shipping.CountryCode)
	}

	if _, err := NormalizeShipping(Shipping{Method: ShippingDelivery}); err == nil {
		t.Fatal("delivery without address must fail")
	}
	if _, err := NormalizeShipping(Shipping{Method: "courier"}); err == nil {
		t.Fatal("unknown method must fail")
	}
}

func TestNewNumber(t *testing.T) {
	number, err := NewNumber(time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NewNumber: %v", err)
	}
	if err := ValidateNumber(number); err != nil {
		t.Fatalf("ValidateNumber(%q): %v", number, err)
	}
	if len(number) != len("ORD-20261212-ABC123") {
		t.Fatalf("number = %q", number)
	}
}

func TestValidateOrder(t *testing.T) {
	order := validOrder()
	if err := Validate(order); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	broken := order
	broken.Totals.TotalAmount++
	if err := Validate(broken); err == nil {
		t.Fatal("totals mismatch must fail")
	}
}

func validItem() Item {
	return Item{
		ID:              uuid.MustParse("aaaaaaaa-aaaa-7aaa-8aaa-aaaaaaaaaaaa"),
		VariantID:       uuid.MustParse("33333333-3333-7333-8333-333333333333"),
		ProductID:       uuid.MustParse("22222222-2222-7222-8222-222222222222"),
		ProductSlug:     "tshirt",
		ProductTitle:    "T-shirt",
		VariantTitle:    "Black / S",
		SKU:             "TSHIRT-BLK-S",
		Quantity:        2,
		UnitPriceAmount: 199900,
		LineTotalAmount: 399800,
		CreatedAt:       time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC),
	}
}

func validOrder() Order {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	customer, _ := NormalizeCustomer(Customer{Name: "Alice", Email: "alice@example.com", Phone: "+7 999 123-45-67"})
	shipping, _ := NormalizeShipping(Shipping{Method: ShippingPickup, PickupPoint: "Office"})
	item := validItem()
	order := Order{
		ID:            uuid.MustParse("99999999-9999-7999-8999-999999999999"),
		Number:        "ORD-20261212-ABC123",
		Status:        StatusPending,
		PaymentStatus: PaymentUnpaid,
		Currency:      "RUB",
		Customer:      customer,
		Shipping:      shipping,
		Items:         []Item{item},
		Totals: Totals{
			SubtotalAmount: 399800,
			TotalAmount:    399800,
		},
		PlacedAt:  now,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	order.ItemCount = 1
	order.TotalQuantity = 2
	return order
}
