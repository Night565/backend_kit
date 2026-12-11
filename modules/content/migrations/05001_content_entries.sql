-- +goose Up
CREATE TABLE content_entries (
    id uuid PRIMARY KEY,
    type text NOT NULL,
    slug text NOT NULL,
    title text NOT NULL,
    excerpt text NOT NULL DEFAULT '',
    blocks jsonb NOT NULL DEFAULT '[]'::jsonb,
    seo jsonb NOT NULL DEFAULT '{}'::jsonb,
    cover_asset_id uuid NULL,
    tags text[] NOT NULL DEFAULT '{}'::text[],
    featured boolean NOT NULL DEFAULT false,
    status text NOT NULL DEFAULT 'draft',
    version bigint NOT NULL DEFAULT 1,
    published_revision_id uuid NULL,
    published_slug text NULL,
    published_at timestamptz NULL,
    created_by uuid NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    archived_at timestamptz NULL,
    CONSTRAINT content_entries_type_check CHECK (type IN ('page', 'article')),
    CONSTRAINT content_entries_slug_check CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$'),
    CONSTRAINT content_entries_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT content_entries_excerpt_check CHECK (char_length(excerpt) <= 500),
    CONSTRAINT content_entries_blocks_check CHECK (jsonb_typeof(blocks) = 'array'),
    CONSTRAINT content_entries_seo_check CHECK (jsonb_typeof(seo) = 'object'),
    CONSTRAINT content_entries_tags_check CHECK (cardinality(tags) <= 20),
    CONSTRAINT content_entries_status_check CHECK (status IN ('draft', 'published', 'archived')),
    CONSTRAINT content_entries_version_check CHECK (version > 0),
    CONSTRAINT content_entries_published_slug_check CHECK (
        published_slug IS NULL OR published_slug ~ '^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$'
    ),
    CONSTRAINT content_entries_publication_check CHECK (
        (status = 'published' AND published_revision_id IS NOT NULL AND published_slug IS NOT NULL AND published_at IS NOT NULL)
        OR (status <> 'published' AND published_revision_id IS NULL AND published_slug IS NULL AND published_at IS NULL)
    ),
    CONSTRAINT content_entries_archived_check CHECK (
        (status = 'archived' AND archived_at IS NOT NULL)
        OR (status <> 'archived' AND archived_at IS NULL)
    )
);

CREATE UNIQUE INDEX content_entries_type_slug_idx ON content_entries (type, slug);
CREATE UNIQUE INDEX content_entries_type_published_slug_idx ON content_entries (type, published_slug)
    WHERE published_slug IS NOT NULL;
CREATE INDEX content_entries_updated_idx ON content_entries (type, updated_at DESC, id DESC);
CREATE INDEX content_entries_status_idx ON content_entries (type, status, published_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS content_entries;
