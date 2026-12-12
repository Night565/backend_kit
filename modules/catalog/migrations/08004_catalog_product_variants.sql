-- +goose Up
CREATE TABLE catalog_product_variants (
    id uuid PRIMARY KEY,
    product_id uuid NOT NULL REFERENCES catalog_products (id) ON DELETE CASCADE,
    sku text NOT NULL,
    title text NOT NULL DEFAULT '',
    option_values jsonb NOT NULL DEFAULT '{}'::jsonb,
    price_amount bigint NOT NULL,
    compare_at_amount bigint NULL,
    available boolean NOT NULL DEFAULT true,
    position integer NOT NULL DEFAULT 0,
    archived_at timestamptz NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT catalog_product_variants_sku_check CHECK (sku ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'),
    CONSTRAINT catalog_product_variants_title_check CHECK (char_length(title) <= 100),
    CONSTRAINT catalog_product_variants_option_values_check CHECK (jsonb_typeof(option_values) = 'object'),
    CONSTRAINT catalog_product_variants_price_check CHECK (price_amount >= 0),
    CONSTRAINT catalog_product_variants_compare_at_check CHECK (
        compare_at_amount IS NULL OR compare_at_amount > price_amount
    ),
    CONSTRAINT catalog_product_variants_position_check CHECK (position >= 0)
);

CREATE UNIQUE INDEX catalog_product_variants_sku_idx
    ON catalog_product_variants (lower(sku))
    WHERE archived_at IS NULL;
CREATE INDEX catalog_product_variants_product_idx
    ON catalog_product_variants (product_id, position, id)
    WHERE archived_at IS NULL;
CREATE INDEX catalog_product_variants_sku_trgm_idx
    ON catalog_product_variants USING gin (sku gin_trgm_ops)
    WHERE archived_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS catalog_product_variants;
