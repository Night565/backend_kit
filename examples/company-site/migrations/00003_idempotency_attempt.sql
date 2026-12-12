-- +goose Up
ALTER TABLE http_idempotency
    ADD COLUMN IF NOT EXISTS attempt text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE http_idempotency
    DROP COLUMN IF EXISTS attempt;
