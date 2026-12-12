-- +goose Up
CREATE TABLE orders_items (
    id uuid PRIMARY KEY,
    order_id uuid NOT NULL REFERENCES orders_orders (id) ON DELETE CASCADE,
    variant_id uuid NOT NULL,
    product_id uuid NOT NULL,
    product_slug text NOT NULL,
    product_title text NOT NULL,
    variant_title text NOT NULL DEFAULT '',
    sku text NOT NULL,
    cover_asset_id uuid NULL,
    quantity integer NOT NULL,
    unit_price_amount bigint NOT NULL,
    compare_at_amount bigint NULL,
    line_total_amount bigint NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT orders_items_quantity_check CHECK (quantity BETWEEN 1 AND 999),
    CONSTRAINT orders_items_product_slug_check CHECK (char_length(product_slug) BETWEEN 1 AND 100),
    CONSTRAINT orders_items_product_title_check CHECK (char_length(product_title) BETWEEN 1 AND 200),
    CONSTRAINT orders_items_variant_title_check CHECK (char_length(variant_title) <= 100),
    CONSTRAINT orders_items_sku_check CHECK (char_length(sku) BETWEEN 1 AND 64),
    CONSTRAINT orders_items_price_check CHECK (unit_price_amount >= 0),
    CONSTRAINT orders_items_compare_at_check CHECK (compare_at_amount IS NULL OR compare_at_amount >= 0),
    CONSTRAINT orders_items_line_total_check CHECK (line_total_amount = unit_price_amount * quantity),
    CONSTRAINT orders_items_unique_variant UNIQUE (order_id, variant_id)
);

CREATE INDEX orders_items_order_idx ON orders_items (order_id, id);

-- +goose Down
DROP TABLE IF EXISTS orders_items;
