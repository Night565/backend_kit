package application

import (
	"time"

	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

func placedEvent(order domain.Order) ports.PlacedEvent {
	customer := ports.EventCustomer{
		Name:  order.Customer.Name,
		Email: order.Customer.Email,
		Phone: order.Customer.Phone,
	}
	shipping := ports.EventAddress{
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
	}
	items := make([]ports.EventItem, 0, len(order.Items))
	for _, item := range order.Items {
		items = append(items, ports.EventItem{
			VariantID:       item.VariantID,
			ProductID:       item.ProductID,
			ProductSlug:     item.ProductSlug,
			ProductTitle:    item.ProductTitle,
			VariantTitle:    item.VariantTitle,
			SKU:             item.SKU,
			CoverAssetID:    item.CoverAssetID,
			Quantity:        item.Quantity,
			UnitPriceAmount: item.UnitPriceAmount,
			LineTotalAmount: item.LineTotalAmount,
		})
	}
	return ports.PlacedEvent{
		OrderID:        order.ID,
		Number:         order.Number,
		UserID:         order.UserID,
		Status:         order.Status.String(),
		PaymentStatus:  order.PaymentStatus.String(),
		Currency:       order.Currency,
		Customer:       customer,
		Shipping:       shipping,
		Comment:        order.Comment,
		Items:          items,
		ItemCount:      order.ItemCount,
		TotalQuantity:  order.TotalQuantity,
		SubtotalAmount: order.Totals.SubtotalAmount,
		DeliveryAmount: order.Totals.DeliveryAmount,
		DiscountAmount: order.Totals.DiscountAmount,
		TaxAmount:      order.Totals.TaxAmount,
		TotalAmount:    order.Totals.TotalAmount,
		PlacedAt:       order.PlacedAt,
	}
}

func statusChangedEvent(order domain.Order, from domain.Status, at time.Time, comment string) ports.StatusChangedEvent {
	return ports.StatusChangedEvent{
		OrderID:       order.ID,
		Number:        order.Number,
		UserID:        order.UserID,
		FromStatus:    from.String(),
		ToStatus:      order.Status.String(),
		PaymentStatus: order.PaymentStatus.String(),
		Currency:      order.Currency,
		Customer: ports.EventCustomer{
			Name:  order.Customer.Name,
			Email: order.Customer.Email,
			Phone: order.Customer.Phone,
		},
		TotalAmount: order.Totals.TotalAmount,
		Comment:     comment,
		At:          at,
	}
}

func paymentChangedEvent(order domain.Order, from domain.PaymentStatus, at time.Time) ports.PaymentChangedEvent {
	reference := ""
	if order.PaymentReference != nil {
		reference = *order.PaymentReference
	}
	if order.PaymentStatus == domain.PaymentRefunded && order.RefundReference != nil {
		reference = *order.RefundReference
	}
	return ports.PaymentChangedEvent{
		OrderID:          order.ID,
		Number:           order.Number,
		UserID:           order.UserID,
		FromStatus:       from.String(),
		ToStatus:         order.PaymentStatus.String(),
		OrderStatus:      order.Status.String(),
		Currency:         order.Currency,
		Customer:         ports.EventCustomer{Name: order.Customer.Name, Email: order.Customer.Email, Phone: order.Customer.Phone},
		TotalAmount:      order.Totals.TotalAmount,
		PaymentReference: reference,
		At:               at,
	}
}
