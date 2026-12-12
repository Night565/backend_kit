package postgres

import (
	"context"
	stderrors "errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

const orderColumns = `o.id, o.number, o.user_id, o.cart_id, o.cart_version, o.status, o.payment_status, o.currency,
	o.customer_name, o.customer_email, o.customer_phone, o.comment,
	o.shipping_method, o.shipping_recipient_name, o.shipping_phone, o.shipping_country_code,
	o.shipping_region, o.shipping_city, o.shipping_postal_code, o.shipping_address_line1,
	o.shipping_address_line2, o.shipping_pickup_point,
	o.subtotal_amount, o.delivery_amount, o.discount_amount, o.tax_amount, o.total_amount,
	o.payment_reference, o.refund_reference, o.paid_at, o.refunded_at, o.placed_at, o.confirmed_at, o.processing_at,
	o.shipped_at, o.completed_at, o.cancelled_at, o.cancel_reason, o.version, o.created_at, o.updated_at`

type orderRepository struct {
	db database.DBTX
}

func (r *orderRepository) Create(ctx context.Context, order domain.Order) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO orders_orders (
			id, number, user_id, cart_id, cart_version, status, payment_status, currency,
			customer_name, customer_email, customer_phone, comment,
			shipping_method, shipping_recipient_name, shipping_phone, shipping_country_code,
			shipping_region, shipping_city, shipping_postal_code, shipping_address_line1,
			shipping_address_line2, shipping_pickup_point,
			subtotal_amount, delivery_amount, discount_amount, tax_amount, total_amount,
			payment_reference, refund_reference, paid_at, refunded_at, placed_at, confirmed_at, processing_at,
			shipped_at, completed_at, cancelled_at, cancel_reason, version, created_at, updated_at
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8,
			$9, $10, $11, $12,
			$13, $14, $15, $16,
			$17, $18, $19, $20,
			$21, $22,
			$23, $24, $25, $26, $27,
			$28, $29, $30, $31, $32, $33,
			$34, $35, $36, $37, $38, $39, $40, $41
		)`,
		order.ID,
		order.Number,
		order.UserID,
		order.CartID,
		order.CartVersion,
		order.Status,
		order.PaymentStatus,
		order.Currency,
		order.Customer.Name,
		order.Customer.Email,
		order.Customer.Phone,
		order.Comment,
		order.Shipping.Method,
		order.Shipping.RecipientName,
		order.Shipping.Phone,
		order.Shipping.CountryCode,
		order.Shipping.Region,
		order.Shipping.City,
		order.Shipping.PostalCode,
		order.Shipping.AddressLine1,
		order.Shipping.AddressLine2,
		order.Shipping.PickupPoint,
		order.Totals.SubtotalAmount,
		order.Totals.DeliveryAmount,
		order.Totals.DiscountAmount,
		order.Totals.TaxAmount,
		order.Totals.TotalAmount,
		order.PaymentReference,
		order.RefundReference,
		order.PaidAt,
		order.RefundedAt,
		order.PlacedAt,
		order.ConfirmedAt,
		order.ProcessingAt,
		order.ShippedAt,
		order.CompletedAt,
		order.CancelledAt,
		order.CancelReason,
		order.Version,
		order.CreatedAt,
		order.UpdatedAt,
	)
	if err != nil {
		return mapOrderConstraint(err)
	}
	return nil
}

func (r *orderRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	order, err := scanOrder(r.db.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders_orders o WHERE o.id = $1`, id), false)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Order{}, ports.ErrNotFound
		}
		return domain.Order{}, fmt.Errorf("postgres: get order: %w", err)
	}
	return order, nil
}

func (r *orderRepository) GetByNumberAndEmail(ctx context.Context, number, email string) (domain.Order, error) {
	order, err := scanOrder(r.db.QueryRow(ctx, `
		SELECT `+orderColumns+`
		FROM orders_orders o
		WHERE o.number = $1 AND lower(o.customer_email) = lower($2)`, number, email), false)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Order{}, ports.ErrNotFound
		}
		return domain.Order{}, fmt.Errorf("postgres: get order by number: %w", err)
	}
	return order, nil
}

func (r *orderRepository) List(ctx context.Context, filter ports.OrderFilter) ([]domain.Order, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	query := strings.Builder{}
	query.WriteString(`SELECT ` + orderColumns + `,
		(SELECT count(*) FROM orders_items i WHERE i.order_id = o.id) AS item_count,
		(SELECT COALESCE(sum(i.quantity), 0) FROM orders_items i WHERE i.order_id = o.id) AS total_quantity
		FROM orders_orders o WHERE `)
	args := make([]any, 0, 12)
	conditions := make([]string, 0, 8)
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.UserID != nil {
		conditions = append(conditions, "o.user_id = "+addArg(*filter.UserID))
	}
	if filter.Status != nil {
		conditions = append(conditions, "o.status = "+addArg(filter.Status.String()))
	}
	if filter.PaymentStatus != nil {
		conditions = append(conditions, "o.payment_status = "+addArg(filter.PaymentStatus.String()))
	}
	if filter.Email != "" {
		conditions = append(conditions, "lower(o.customer_email) = lower("+addArg(filter.Email)+")")
	}
	if filter.Number != "" {
		conditions = append(conditions, "o.number = "+addArg(filter.Number))
	}
	if filter.From != nil {
		conditions = append(conditions, "o.created_at >= "+addArg(*filter.From))
	}
	if filter.To != nil {
		conditions = append(conditions, "o.created_at < "+addArg(*filter.To))
	}
	if filter.Cursor.ID != uuid.Nil {
		conditions = append(conditions,
			fmt.Sprintf("(o.created_at, o.id) < (%s, %s)", addArg(filter.Cursor.CreatedAt), addArg(filter.Cursor.ID)))
	}
	if len(conditions) == 0 {
		conditions = append(conditions, "true")
	}
	query.WriteString(strings.Join(conditions, " AND "))
	query.WriteString(" ORDER BY o.created_at DESC, o.id DESC LIMIT " + addArg(limit))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list orders: %w", err)
	}
	defer rows.Close()

	orders := make([]domain.Order, 0, limit)
	for rows.Next() {
		order, err := scanOrder(rows, true)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan order: %w", err)
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate orders: %w", err)
	}
	return orders, nil
}

func (r *orderRepository) Save(ctx context.Context, order domain.Order, expectedVersion int64) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE orders_orders
		SET status = $2,
			payment_status = $3,
			payment_reference = $4,
			refund_reference = $5,
			paid_at = $6,
			refunded_at = $7,
			confirmed_at = $8,
			processing_at = $9,
			shipped_at = $10,
			completed_at = $11,
			cancelled_at = $12,
			cancel_reason = $13,
			updated_at = $14,
			version = version + 1
		WHERE id = $1 AND version = $15`,
		order.ID,
		order.Status,
		order.PaymentStatus,
		order.PaymentReference,
		order.RefundReference,
		order.PaidAt,
		order.RefundedAt,
		order.ConfirmedAt,
		order.ProcessingAt,
		order.ShippedAt,
		order.CompletedAt,
		order.CancelledAt,
		order.CancelReason,
		order.UpdatedAt,
		expectedVersion,
	)
	if err != nil {
		return false, fmt.Errorf("postgres: save order: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanOrder(row rowScanner, withCounts bool) (domain.Order, error) {
	var order domain.Order
	var status, paymentStatus, shippingMethod string
	targets := []any{
		&order.ID,
		&order.Number,
		&order.UserID,
		&order.CartID,
		&order.CartVersion,
		&status,
		&paymentStatus,
		&order.Currency,
		&order.Customer.Name,
		&order.Customer.Email,
		&order.Customer.Phone,
		&order.Comment,
		&shippingMethod,
		&order.Shipping.RecipientName,
		&order.Shipping.Phone,
		&order.Shipping.CountryCode,
		&order.Shipping.Region,
		&order.Shipping.City,
		&order.Shipping.PostalCode,
		&order.Shipping.AddressLine1,
		&order.Shipping.AddressLine2,
		&order.Shipping.PickupPoint,
		&order.Totals.SubtotalAmount,
		&order.Totals.DeliveryAmount,
		&order.Totals.DiscountAmount,
		&order.Totals.TaxAmount,
		&order.Totals.TotalAmount,
		&order.PaymentReference,
		&order.RefundReference,
		&order.PaidAt,
		&order.RefundedAt,
		&order.PlacedAt,
		&order.ConfirmedAt,
		&order.ProcessingAt,
		&order.ShippedAt,
		&order.CompletedAt,
		&order.CancelledAt,
		&order.CancelReason,
		&order.Version,
		&order.CreatedAt,
		&order.UpdatedAt,
	}
	if withCounts {
		targets = append(targets, &order.ItemCount, &order.TotalQuantity)
	}
	if err := row.Scan(targets...); err != nil {
		return domain.Order{}, err
	}
	order.Status = domain.Status(status)
	order.PaymentStatus = domain.PaymentStatus(paymentStatus)
	order.Shipping.Method = domain.ShippingMethod(shippingMethod)
	return order, nil
}

func mapOrderConstraint(err error) error {
	var pgErr *pgconn.PgError
	if !stderrors.As(err, &pgErr) {
		return fmt.Errorf("postgres: create order: %w", err)
	}
	switch pgErr.ConstraintName {
	case "orders_orders_number_idx":
		return ports.ErrNumberConflict
	case "orders_orders_cart_idx":
		return ports.ErrConflict
	default:
		return fmt.Errorf("postgres: create order: %w", err)
	}
}

var _ ports.OrderRepository = (*orderRepository)(nil)
