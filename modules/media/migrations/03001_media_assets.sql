-- +goose Up
CREATE TABLE media_assets (
    id uuid PRIMARY KEY,
    owner_id uuid NOT NULL,
    visibility text NOT NULL DEFAULT 'private',
    mime text NOT NULL,
    size_bytes bigint NOT NULL,
    width integer NOT NULL,
    height integer NOT NULL,
    checksum bytea NOT NULL,
    original_name text NOT NULL,
    alt text NOT NULL DEFAULT '',
    title text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    deleted_at timestamptz,
    CONSTRAINT media_assets_visibility_check CHECK (visibility IN ('public', 'private')),
    CONSTRAINT media_assets_mime_check CHECK (mime ~ '^image/[a-z0-9.+-]+$'),
    CONSTRAINT media_assets_size_check CHECK (size_bytes > 0),
    CONSTRAINT media_assets_dimensions_check CHECK (width > 0 AND height > 0),
    CONSTRAINT media_assets_checksum_check CHECK (octet_length(checksum) = 32),
    CONSTRAINT media_assets_original_name_check CHECK (char_length(original_name) BETWEEN 1 AND 255),
    CONSTRAINT media_assets_alt_check CHECK (char_length(alt) <= 500),
    CONSTRAINT media_assets_title_check CHECK (char_length(title) <= 200),
    CONSTRAINT media_assets_version_check CHECK (version > 0)
);

CREATE INDEX media_assets_owner_idx
    ON media_assets (owner_id, id DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX media_assets_visibility_idx
    ON media_assets (visibility, id DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX media_assets_deleted_idx
    ON media_assets (deleted_at)
    WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS media_assets;
