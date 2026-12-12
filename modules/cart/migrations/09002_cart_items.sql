-- +goose Up
CREATE TABLE cart_items (
    id uuid PRIMARY KEY,
    cart_id uuid NOT NULL REFERENCES cart_carts (id) ON DELETE CASCADE,
    variant_id uuid NOT NULL,
    product_id uuid NOT NULL,
    product_slug text NOT NULL,
    product_title text NOT NULL,
    variant_title text NOT NULL DEFAULT '',
    sku text NOT NULL,
    cover_asset_id uuid NULL,
    quantity integer NOT NULL,
    added_unit_price_amount bigint NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT cart_items_quantity_check CHECK (quantity > 0),
    CONSTRAINT cart_items_price_check CHECK (added_unit_price_amount >= 0),
    CONSTRAINT cart_items_product_slug_check CHECK (char_length(product_slug) BETWEEN 1 AND 100),
    CONSTRAINT cart_items_product_title_check CHECK (char_length(product_title) BETWEEN 1 AND 200),
    CONSTRAINT cart_items_variant_title_check CHECK (char_length(variant_title) <= 100),
    CONSTRAINT cart_items_sku_check CHECK (char_length(sku) BETWEEN 1 AND 64),
    CONSTRAINT cart_items_unique_variant UNIQUE (cart_id, variant_id)
);

CREATE INDEX cart_items_cart_idx
    ON cart_items (cart_id, created_at, id);

-- +goose Down
DROP TABLE IF EXISTS cart_items;
