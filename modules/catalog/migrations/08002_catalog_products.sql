-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public;

CREATE TABLE catalog_products (
    id uuid PRIMARY KEY,
    slug text NOT NULL,
    title text NOT NULL,
    short_description text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'draft',
    currency text NOT NULL,
    featured boolean NOT NULL DEFAULT false,
    attributes jsonb NOT NULL DEFAULT '{}'::jsonb,
    options jsonb NOT NULL DEFAULT '[]'::jsonb,
    seo jsonb NOT NULL DEFAULT '{}'::jsonb,
    price_from_amount bigint NULL,
    price_to_amount bigint NULL,
    published_at timestamptz NULL,
    version bigint NOT NULL DEFAULT 1,
    created_by uuid NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    archived_at timestamptz NULL,
    CONSTRAINT catalog_products_slug_check CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$'),
    CONSTRAINT catalog_products_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT catalog_products_short_description_check CHECK (char_length(short_description) <= 500),
    CONSTRAINT catalog_products_description_check CHECK (char_length(description) <= 20000),
    CONSTRAINT catalog_products_status_check CHECK (status IN ('draft', 'published', 'archived')),
    CONSTRAINT catalog_products_currency_check CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT catalog_products_attributes_check CHECK (jsonb_typeof(attributes) = 'object'),
    CONSTRAINT catalog_products_options_check CHECK (jsonb_typeof(options) = 'array'),
    CONSTRAINT catalog_products_seo_check CHECK (jsonb_typeof(seo) = 'object'),
    CONSTRAINT catalog_products_price_from_check CHECK (price_from_amount IS NULL OR price_from_amount >= 0),
    CONSTRAINT catalog_products_price_to_check CHECK (price_to_amount IS NULL OR price_to_amount >= 0),
    CONSTRAINT catalog_products_price_range_check CHECK (
        (price_from_amount IS NULL AND price_to_amount IS NULL)
        OR (
            price_from_amount IS NOT NULL
            AND price_to_amount IS NOT NULL
            AND price_from_amount <= price_to_amount
        )
    ),
    CONSTRAINT catalog_products_version_check CHECK (version > 0),
    CONSTRAINT catalog_products_publication_check CHECK (
        (status = 'published' AND published_at IS NOT NULL)
        OR (status <> 'published' AND published_at IS NULL)
    ),
    CONSTRAINT catalog_products_archived_check CHECK (
        (status = 'archived' AND archived_at IS NOT NULL)
        OR (status <> 'archived' AND archived_at IS NULL)
    )
);

CREATE UNIQUE INDEX catalog_products_slug_idx ON catalog_products (slug);
CREATE INDEX catalog_products_status_idx ON catalog_products (status, published_at DESC, id DESC);
CREATE INDEX catalog_products_updated_idx ON catalog_products (updated_at DESC, id DESC);
CREATE INDEX catalog_products_price_idx ON catalog_products (price_from_amount, id);
CREATE INDEX catalog_products_title_trgm_idx ON catalog_products USING gin (title gin_trgm_ops);
CREATE INDEX catalog_products_featured_idx ON catalog_products (featured)
    WHERE featured = true AND status = 'published';

-- +goose Down
DROP TABLE IF EXISTS catalog_products;
