-- +goose Up
CREATE TABLE IF NOT EXISTS kit_app_test (
    id integer PRIMARY KEY
);

-- +goose Down
DROP TABLE IF EXISTS kit_app_test;
