-- +goose Up
SELECT pg_sleep(0.3);

CREATE TABLE IF NOT EXISTS kit_lock_test (
    id integer PRIMARY KEY
);

-- +goose Down
DROP TABLE IF EXISTS kit_lock_test;
