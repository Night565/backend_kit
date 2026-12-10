-- +goose Up
CREATE TABLE demo_items (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO demo_items (name) VALUES ('First demo item'), ('Second demo item');

-- +goose Down
DROP TABLE IF EXISTS demo_items;
