-- +goose Up
CREATE TABLE media_blob_intents (
    storage_key text PRIMARY KEY,
    created_at timestamptz NOT NULL
);

CREATE INDEX media_blob_intents_created_idx ON media_blob_intents (created_at);

-- +goose Down
DROP TABLE IF EXISTS media_blob_intents;
