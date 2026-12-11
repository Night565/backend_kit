-- +goose Up
CREATE TABLE notifications_templates (
    id uuid PRIMARY KEY,
    key text NOT NULL,
    name text NOT NULL,
    subject text NOT NULL,
    text_body text NOT NULL,
    html_body text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT notifications_templates_key_check CHECK (key ~ '^[a-z][a-z0-9_.-]{0,63}$'),
    CONSTRAINT notifications_templates_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
    CONSTRAINT notifications_templates_subject_check CHECK (char_length(subject) BETWEEN 1 AND 998),
    CONSTRAINT notifications_templates_text_check CHECK (octet_length(text_body) BETWEEN 1 AND 131072),
    CONSTRAINT notifications_templates_html_check CHECK (octet_length(html_body) <= 131072),
    CONSTRAINT notifications_templates_version_check CHECK (version > 0)
);

CREATE UNIQUE INDEX notifications_templates_key_idx ON notifications_templates (key);
CREATE INDEX notifications_templates_updated_idx ON notifications_templates (updated_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS notifications_templates;
