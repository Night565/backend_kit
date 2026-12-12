-- +goose Up
CREATE TABLE orders_orders (
    id uuid PRIMARY KEY,
    number text NOT NULL,
    user_id uuid NULL,
    cart_id uuid NULL,
    cart_version bigint NULL,
    status text NOT NULL,
    payment_status text NOT NULL DEFAULT 'unpaid',
    currency text NOT NULL,
    customer_name text NOT NULL,
    customer_email text NOT NULL,
    customer_phone text NOT NULL,
    comment text NOT NULL DEFAULT '',
    shipping_method text NOT NULL,
    shipping_recipient_name text NOT NULL DEFAULT '',
    shipping_phone text NOT NULL DEFAULT '',
    shipping_country_code text NOT NULL DEFAULT '',
    shipping_region text NOT NULL DEFAULT '',
    shipping_city text NOT NULL DEFAULT '',
    shipping_postal_code text NOT NULL DEFAULT '',
    shipping_address_line1 text NOT NULL DEFAULT '',
    shipping_address_line2 text NOT NULL DEFAULT '',
    shipping_pickup_point text NOT NULL DEFAULT '',
    subtotal_amount bigint NOT NULL,
    delivery_amount bigint NOT NULL DEFAULT 0,
    discount_amount bigint NOT NULL DEFAULT 0,
    tax_amount bigint NOT NULL DEFAULT 0,
    total_amount bigint NOT NULL,
    payment_reference text NULL,
    refund_reference text NULL,
    paid_at timestamptz NULL,
    refunded_at timestamptz NULL,
    placed_at timestamptz NOT NULL,
    confirmed_at timestamptz NULL,
    processing_at timestamptz NULL,
    shipped_at timestamptz NULL,
    completed_at timestamptz NULL,
    cancelled_at timestamptz NULL,
    cancel_reason text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT orders_orders_number_check CHECK (char_length(number) BETWEEN 4 AND 40),
    CONSTRAINT orders_orders_status_check CHECK (
        status IN ('pending', 'confirmed', 'processing', 'shipped', 'completed', 'cancelled')
    ),
    CONSTRAINT orders_orders_payment_status_check CHECK (
        payment_status IN ('unpaid', 'paid', 'refunded')
    ),
    CONSTRAINT orders_orders_currency_check CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT orders_orders_customer_name_check CHECK (char_length(btrim(customer_name)) BETWEEN 1 AND 200),
    CONSTRAINT orders_orders_customer_email_check CHECK (char_length(customer_email) BETWEEN 3 AND 254),
    CONSTRAINT orders_orders_customer_phone_check CHECK (char_length(btrim(customer_phone)) BETWEEN 3 AND 32),
    CONSTRAINT orders_orders_comment_check CHECK (char_length(comment) <= 2000),
    CONSTRAINT orders_orders_cancel_reason_check CHECK (char_length(cancel_reason) <= 2000),
    CONSTRAINT orders_orders_shipping_method_check CHECK (shipping_method IN ('pickup', 'delivery')),
    CONSTRAINT orders_orders_shipping_check CHECK (
        shipping_method <> 'delivery' OR (
            char_length(btrim(shipping_recipient_name)) BETWEEN 1 AND 200
            AND char_length(btrim(shipping_phone)) BETWEEN 3 AND 32
            AND shipping_country_code ~ '^[A-Z]{2}$'
            AND char_length(btrim(shipping_region)) BETWEEN 1 AND 200
            AND char_length(btrim(shipping_city)) BETWEEN 1 AND 120
            AND char_length(btrim(shipping_postal_code)) BETWEEN 2 AND 20
            AND char_length(btrim(shipping_address_line1)) BETWEEN 1 AND 200
        )
    ),
    CONSTRAINT orders_orders_cart_check CHECK (
        (cart_id IS NULL AND cart_version IS NULL)
        OR (cart_id IS NOT NULL AND cart_version IS NOT NULL AND cart_version > 0)
    ),
    CONSTRAINT orders_orders_amounts_check CHECK (
        subtotal_amount >= 0
        AND delivery_amount >= 0
        AND discount_amount >= 0
        AND discount_amount <= subtotal_amount
        AND tax_amount >= 0
        AND total_amount = subtotal_amount + delivery_amount - discount_amount + tax_amount
    ),
    CONSTRAINT orders_orders_version_check CHECK (version > 0)
);

CREATE UNIQUE INDEX orders_orders_number_idx ON orders_orders (number);
CREATE UNIQUE INDEX orders_orders_cart_idx
    ON orders_orders (cart_id, cart_version)
    WHERE cart_id IS NOT NULL;
CREATE INDEX orders_orders_user_idx
    ON orders_orders (user_id, created_at DESC, id DESC)
    WHERE user_id IS NOT NULL;
CREATE INDEX orders_orders_status_idx ON orders_orders (status, created_at DESC, id DESC);
CREATE INDEX orders_orders_payment_idx ON orders_orders (payment_status, created_at DESC, id DESC);
CREATE INDEX orders_orders_email_idx ON orders_orders (lower(customer_email), created_at DESC, id DESC);
CREATE INDEX orders_orders_created_idx ON orders_orders (created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS orders_orders;
