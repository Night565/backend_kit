-- +goose Up
CREATE TABLE media_variants (
    asset_id uuid NOT NULL REFERENCES media_assets (id) ON DELETE CASCADE,
    name text NOT NULL,
    mime text NOT NULL,
    size_bytes bigint NOT NULL,
    width integer NOT NULL,
    height integer NOT NULL,
    checksum bytea NOT NULL,
    storage_key text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (asset_id, name),
    CONSTRAINT media_variants_name_check CHECK (name ~ '^[a-z][a-z0-9_]*$'),
    CONSTRAINT media_variants_mime_check CHECK (mime ~ '^image/[a-z0-9.+-]+$'),
    CONSTRAINT media_variants_size_check CHECK (size_bytes > 0),
    CONSTRAINT media_variants_dimensions_check CHECK (width > 0 AND height > 0),
    CONSTRAINT media_variants_checksum_check CHECK (octet_length(checksum) = 32)
);

-- +goose Down
DROP TABLE IF EXISTS media_variants;
