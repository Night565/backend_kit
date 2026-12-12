-- +goose Up
CREATE TABLE catalog_product_images (
    product_id uuid NOT NULL REFERENCES catalog_products (id) ON DELETE CASCADE,
    asset_id uuid NOT NULL,
    alt text NOT NULL DEFAULT '',
    position integer NOT NULL DEFAULT 0,
    PRIMARY KEY (product_id, asset_id),
    CONSTRAINT catalog_product_images_alt_check CHECK (char_length(alt) <= 300),
    CONSTRAINT catalog_product_images_position_check CHECK (position >= 0)
);

CREATE INDEX catalog_product_images_product_idx
    ON catalog_product_images (product_id, position, asset_id);

-- +goose Down
DROP TABLE IF EXISTS catalog_product_images;
