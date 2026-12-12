-- +goose Up
CREATE TABLE orders_history (
    id uuid PRIMARY KEY,
    order_id uuid NOT NULL REFERENCES orders_orders (id) ON DELETE CASCADE,
    event_type text NOT NULL,
    from_status text NULL,
    to_status text NULL,
    from_payment_status text NULL,
    to_payment_status text NULL,
    actor_type text NOT NULL,
    actor_id uuid NULL,
    comment text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    CONSTRAINT orders_history_event_type_check CHECK (
        event_type IN ('placed', 'status_changed', 'payment_changed', 'note')
    ),
    CONSTRAINT orders_history_from_status_check CHECK (
        from_status IS NULL OR from_status IN ('pending', 'confirmed', 'processing', 'shipped', 'completed', 'cancelled')
    ),
    CONSTRAINT orders_history_to_status_check CHECK (
        to_status IS NULL OR to_status IN ('pending', 'confirmed', 'processing', 'shipped', 'completed', 'cancelled')
    ),
    CONSTRAINT orders_history_from_payment_check CHECK (
        from_payment_status IS NULL OR from_payment_status IN ('unpaid', 'paid', 'refunded')
    ),
    CONSTRAINT orders_history_to_payment_check CHECK (
        to_payment_status IS NULL OR to_payment_status IN ('unpaid', 'paid', 'refunded')
    ),
    CONSTRAINT orders_history_actor_type_check CHECK (actor_type IN ('customer', 'admin', 'system', 'payment')),
    CONSTRAINT orders_history_comment_check CHECK (char_length(comment) <= 2000)
);

CREATE INDEX orders_history_order_idx ON orders_history (order_id, created_at, id);

-- +goose Down
DROP TABLE IF EXISTS orders_history;
