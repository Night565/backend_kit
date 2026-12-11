-- +goose Up
CREATE TABLE auth_users (
    id uuid PRIMARY KEY,
    email text NOT NULL,
    password_hash text NOT NULL,
    role text NOT NULL DEFAULT 'user',
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT auth_users_email_check CHECK (email = lower(email) AND email <> '' AND char_length(email) <= 254),
    CONSTRAINT auth_users_password_hash_check CHECK (password_hash <> ''),
    CONSTRAINT auth_users_role_check CHECK (role IN ('user', 'admin')),
    CONSTRAINT auth_users_status_check CHECK (status IN ('active', 'disabled'))
);

CREATE UNIQUE INDEX auth_users_email_lower_key ON auth_users (lower(email));

-- +goose Down
DROP TABLE IF EXISTS auth_users;
