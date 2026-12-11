-- +goose Up
CREATE TABLE access_role_permissions (
    role text NOT NULL REFERENCES access_roles (name) ON DELETE CASCADE,
    permission text NOT NULL,
    PRIMARY KEY (role, permission),
    CONSTRAINT access_role_permissions_permission_check
        CHECK (
            char_length(permission) BETWEEN 3 AND 128
            AND permission ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$'
        )
);

-- +goose Down
DROP TABLE IF EXISTS access_role_permissions;
