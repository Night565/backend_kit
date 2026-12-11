-- +goose Up
CREATE TABLE auth_password_resets (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES auth_users (id) ON DELETE CASCADE,
    token_hash bytea NOT NULL,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    CONSTRAINT auth_password_resets_token_hash_key UNIQUE (token_hash),
    CONSTRAINT auth_password_resets_token_hash_check CHECK (octet_length(token_hash) = 32),
    CONSTRAINT auth_password_resets_expiry_check CHECK (expires_at > created_at)
);

CREATE INDEX auth_password_resets_user_idx
    ON auth_password_resets (user_id, created_at DESC);

CREATE INDEX auth_password_resets_cleanup_idx
    ON auth_password_resets (expires_at, used_at);

-- +goose Down
DROP TABLE IF EXISTS auth_password_resets;
