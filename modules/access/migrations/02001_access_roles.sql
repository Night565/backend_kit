-- +goose Up
CREATE TABLE access_roles (
    name text PRIMARY KEY,
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT access_roles_name_check CHECK (name ~ '^[a-z][a-z0-9_]*$'),
    CONSTRAINT access_roles_version_check CHECK (version > 0)
);

INSERT INTO access_roles (name, version, created_at, updated_at)
VALUES ('user', 1, now(), now());

-- +goose Down
DROP TABLE IF EXISTS access_roles;
