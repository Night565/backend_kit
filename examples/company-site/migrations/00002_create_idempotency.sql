-- +goose Up
CREATE TABLE IF NOT EXISTS http_idempotency (
    key text PRIMARY KEY,
    fingerprint text NOT NULL,
    in_progress boolean NOT NULL,
    status integer,
    header jsonb,
    body bytea,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

CREATE INDEX IF NOT EXISTS http_idempotency_expires_at_idx
    ON http_idempotency (expires_at);

-- +goose Down
DROP TABLE IF EXISTS http_idempotency;
