-- +goose Up
CREATE INDEX content_entries_published_refs_idx ON content_entries (published_at, id)
    WHERE status = 'published';

-- +goose Down
DROP INDEX IF EXISTS content_entries_published_refs_idx;
