-- +goose Up
CREATE TABLE catalog_product_categories (
    product_id uuid NOT NULL REFERENCES catalog_products (id) ON DELETE CASCADE,
    category_id uuid NOT NULL REFERENCES catalog_categories (id) ON DELETE RESTRICT,
    position integer NOT NULL DEFAULT 0,
    PRIMARY KEY (product_id, category_id),
    CONSTRAINT catalog_product_categories_position_check CHECK (position >= 0)
);

CREATE INDEX catalog_product_categories_category_idx
    ON catalog_product_categories (category_id, product_id);

-- +goose Down
DROP TABLE IF EXISTS catalog_product_categories;
