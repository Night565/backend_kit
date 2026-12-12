-- +goose Up
CREATE TABLE catalog_categories (
    id uuid PRIMARY KEY,
    parent_id uuid NULL REFERENCES catalog_categories (id) ON DELETE RESTRICT,
    slug text NOT NULL,
    title text NOT NULL,
    description text NOT NULL DEFAULT '',
    cover_asset_id uuid NULL,
    seo jsonb NOT NULL DEFAULT '{}'::jsonb,
    position integer NOT NULL DEFAULT 0,
    status text NOT NULL DEFAULT 'active',
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    archived_at timestamptz NULL,
    CONSTRAINT catalog_categories_slug_check CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$'),
    CONSTRAINT catalog_categories_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT catalog_categories_description_check CHECK (char_length(description) <= 5000),
    CONSTRAINT catalog_categories_seo_check CHECK (jsonb_typeof(seo) = 'object'),
    CONSTRAINT catalog_categories_position_check CHECK (position >= 0),
    CONSTRAINT catalog_categories_status_check CHECK (status IN ('active', 'hidden', 'archived')),
    CONSTRAINT catalog_categories_version_check CHECK (version > 0),
    CONSTRAINT catalog_categories_parent_check CHECK (parent_id IS DISTINCT FROM id),
    CONSTRAINT catalog_categories_archived_check CHECK (
        (status = 'archived' AND archived_at IS NOT NULL)
        OR (status <> 'archived' AND archived_at IS NULL)
    )
);

CREATE UNIQUE INDEX catalog_categories_slug_idx ON catalog_categories (slug);
CREATE INDEX catalog_categories_parent_idx ON catalog_categories (parent_id, position, id);
CREATE INDEX catalog_categories_status_idx ON catalog_categories (status);

-- +goose Down
DROP TABLE IF EXISTS catalog_categories;
