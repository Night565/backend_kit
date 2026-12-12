-- +goose Up
CREATE TABLE cart_carts (
    id uuid PRIMARY KEY,
    user_id uuid NULL,
    guest_token_hash bytea NULL,
    currency text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    expires_at timestamptz NULL,
    CONSTRAINT cart_carts_currency_check CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT cart_carts_owner_check CHECK (num_nonnulls(user_id, guest_token_hash) = 1),
    CONSTRAINT cart_carts_guest_token_check CHECK (
        guest_token_hash IS NULL OR octet_length(guest_token_hash) = 32
    ),
    CONSTRAINT cart_carts_version_check CHECK (version > 0)
);

CREATE UNIQUE INDEX cart_carts_user_idx
    ON cart_carts (user_id)
    WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX cart_carts_guest_token_idx
    ON cart_carts (guest_token_hash)
    WHERE guest_token_hash IS NOT NULL;
CREATE INDEX cart_carts_expires_idx
    ON cart_carts (expires_at)
    WHERE expires_at IS NOT NULL;
CREATE INDEX cart_carts_updated_idx
    ON cart_carts (updated_at);

-- +goose Down
DROP TABLE IF EXISTS cart_carts;
