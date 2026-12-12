package domain

import (
	stderrors "errors"
	"testing"
)

func TestValidateQuantity(t *testing.T) {
	limits := Limits{MaxQuantityPerLine: 5}
	tests := []struct {
		name     string
		quantity int
		wantCode string
	}{
		{name: "zero", quantity: 0, wantCode: "min"},
		{name: "negative", quantity: -1, wantCode: "min"},
		{name: "minimum", quantity: 1},
		{name: "maximum", quantity: 5},
		{name: "above maximum", quantity: 6, wantCode: "max"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := limits.ValidateQuantity(test.quantity)
			if test.wantCode == "" {
				if err != nil {
					t.Fatalf("ValidateQuantity(%d) error = %v", test.quantity, err)
				}
				return
			}
			var fieldErr *FieldError
			if !stderrors.As(err, &fieldErr) {
				t.Fatalf("ValidateQuantity(%d) error = %v, want FieldError", test.quantity, err)
			}
			if fieldErr.Field != "quantity" || fieldErr.Code != test.wantCode {
				t.Fatalf("ValidateQuantity(%d) = %s/%s, want quantity/%s",
					test.quantity, fieldErr.Field, fieldErr.Code, test.wantCode)
			}
		})
	}
}

func TestLimitsWithDefaults(t *testing.T) {
	limits := Limits{}.WithDefaults()
	if limits.MaxItems != DefaultMaxItems {
		t.Fatalf("MaxItems = %d, want %d", limits.MaxItems, DefaultMaxItems)
	}
	if limits.MaxQuantityPerLine != DefaultMaxQuantityPerLine {
		t.Fatalf("MaxQuantityPerLine = %d, want %d", limits.MaxQuantityPerLine, DefaultMaxQuantityPerLine)
	}
}

func TestNormalizeCurrency(t *testing.T) {
	tests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{input: "", want: DefaultCurrency},
		{input: " rub ", want: "RUB"},
		{input: "USD", want: "USD"},
		{input: "RU", wantErr: true},
		{input: "RUBL", wantErr: true},
		{input: "R1B", wantErr: true},
	}
	for _, test := range tests {
		got, err := NormalizeCurrency(test.input)
		if test.wantErr {
			if err == nil {
				t.Fatalf("NormalizeCurrency(%q) error = nil, want error", test.input)
			}
			continue
		}
		if err != nil {
			t.Fatalf("NormalizeCurrency(%q) error = %v", test.input, err)
		}
		if got != test.want {
			t.Fatalf("NormalizeCurrency(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestCartExpired(t *testing.T) {
	cart := Cart{}
	if cart.Expired(cart.CreatedAt) {
		t.Fatal("cart without expiry must not be expired")
	}
}
