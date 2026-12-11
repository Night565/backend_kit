-- +goose Up
CREATE TABLE content_revisions (
    id uuid PRIMARY KEY,
    entry_id uuid NOT NULL REFERENCES content_entries (id) ON DELETE CASCADE,
    revision integer NOT NULL,
    slug text NOT NULL,
    title text NOT NULL,
    excerpt text NOT NULL DEFAULT '',
    blocks jsonb NOT NULL DEFAULT '[]'::jsonb,
    seo jsonb NOT NULL DEFAULT '{}'::jsonb,
    cover_asset_id uuid NULL,
    tags text[] NOT NULL DEFAULT '{}'::text[],
    featured boolean NOT NULL DEFAULT false,
    created_by uuid NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT content_revisions_revision_check CHECK (revision > 0),
    CONSTRAINT content_revisions_slug_check CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$'),
    CONSTRAINT content_revisions_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT content_revisions_excerpt_check CHECK (char_length(excerpt) <= 500),
    CONSTRAINT content_revisions_blocks_check CHECK (jsonb_typeof(blocks) = 'array'),
    CONSTRAINT content_revisions_seo_check CHECK (jsonb_typeof(seo) = 'object'),
    CONSTRAINT content_revisions_tags_check CHECK (cardinality(tags) <= 20)
);

CREATE UNIQUE INDEX content_revisions_entry_revision_idx ON content_revisions (entry_id, revision);
CREATE INDEX content_revisions_entry_idx ON content_revisions (entry_id, revision DESC);

ALTER TABLE content_entries
    ADD CONSTRAINT content_entries_published_revision_fk
    FOREIGN KEY (published_revision_id) REFERENCES content_revisions (id)
    ON DELETE RESTRICT
    DEFERRABLE INITIALLY DEFERRED;

-- +goose Down
ALTER TABLE content_entries DROP CONSTRAINT IF EXISTS content_entries_published_revision_fk;
DROP TABLE IF EXISTS content_revisions;
