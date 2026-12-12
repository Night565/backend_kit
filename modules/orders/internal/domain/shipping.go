package domain

import "strings"

type ShippingMethod string

const (
	ShippingPickup   ShippingMethod = "pickup"
	ShippingDelivery ShippingMethod = "delivery"
)

func ParseShippingMethod(raw string) (ShippingMethod, error) {
	method := ShippingMethod(strings.ToLower(strings.TrimSpace(raw)))
	switch method {
	case ShippingPickup, ShippingDelivery:
		return method, nil
	default:
		return "", &FieldError{Field: "shipping.method", Code: "oneof"}
	}
}

func (m ShippingMethod) Valid() bool {
	return m == ShippingPickup || m == ShippingDelivery
}

func (m ShippingMethod) String() string {
	return string(m)
}

type Customer struct {
	Name  string
	Email string
	Phone string
}

func NormalizeCustomer(customer Customer) (Customer, error) {
	name, err := NormalizeRequiredText(customer.Name, MaxNameLength, "customer.name")
	if err != nil {
		return Customer{}, err
	}
	email, err := NormalizeEmail(customer.Email)
	if err != nil {
		return Customer{}, err
	}
	phone, err := NormalizePhone(customer.Phone)
	if err != nil {
		return Customer{}, err
	}
	return Customer{Name: name, Email: email, Phone: phone}, nil
}

type Shipping struct {
	Method        ShippingMethod
	RecipientName string
	Phone         string
	CountryCode   string
	Region        string
	City          string
	PostalCode    string
	AddressLine1  string
	AddressLine2  string
	PickupPoint   string
}

func NormalizeShipping(shipping Shipping) (Shipping, error) {
	if !shipping.Method.Valid() {
		return Shipping{}, &FieldError{Field: "shipping.method", Code: "oneof"}
	}

	result := Shipping{Method: shipping.Method}
	var err error
	switch shipping.Method {
	case ShippingDelivery:
		result.RecipientName, err = NormalizeRequiredText(shipping.RecipientName, MaxNameLength, "shipping.recipient_name")
		if err != nil {
			return Shipping{}, err
		}
		result.Phone, err = NormalizePhone(shipping.Phone)
		if err != nil {
			return Shipping{}, err
		}
		result.CountryCode = strings.ToUpper(strings.TrimSpace(shipping.CountryCode))
		if !countryPattern.MatchString(result.CountryCode) {
			return Shipping{}, &FieldError{Field: "shipping.country_code", Code: "iso3166"}
		}
		result.Region, err = NormalizeRequiredText(shipping.Region, MaxRegionLength, "shipping.region")
		if err != nil {
			return Shipping{}, err
		}
		result.City, err = NormalizeRequiredText(shipping.City, MaxCityLength, "shipping.city")
		if err != nil {
			return Shipping{}, err
		}
		result.PostalCode = strings.TrimSpace(shipping.PostalCode)
		if !postalPattern.MatchString(result.PostalCode) {
			return Shipping{}, &FieldError{Field: "shipping.postal_code", Code: "invalid"}
		}
		result.AddressLine1, err = NormalizeRequiredText(shipping.AddressLine1, MaxAddressLength, "shipping.address_line1")
		if err != nil {
			return Shipping{}, err
		}
		result.AddressLine2, err = NormalizeText(shipping.AddressLine2, MaxAddressLength, "shipping.address_line2")
		if err != nil {
			return Shipping{}, err
		}
	case ShippingPickup:
		result.PickupPoint, err = NormalizeText(shipping.PickupPoint, MaxPickupLength, "shipping.pickup_point")
		if err != nil {
			return Shipping{}, err
		}
	}
	return result, nil
}
