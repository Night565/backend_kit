-- +goose Up
CREATE TABLE notifications_rules (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    event_name text NOT NULL,
    template_key text NOT NULL REFERENCES notifications_templates (key) ON UPDATE CASCADE ON DELETE RESTRICT,
    enabled boolean NOT NULL DEFAULT true,
    recipients jsonb NOT NULL,
    reply_to_path text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT notifications_rules_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
    CONSTRAINT notifications_rules_event_check CHECK (
        char_length(event_name) <= 128
        AND event_name ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$'
    ),
    CONSTRAINT notifications_rules_recipients_check CHECK (jsonb_typeof(recipients) = 'object'),
    CONSTRAINT notifications_rules_reply_to_check CHECK (char_length(reply_to_path) <= 256),
    CONSTRAINT notifications_rules_version_check CHECK (version > 0)
);

CREATE INDEX notifications_rules_event_idx
    ON notifications_rules (event_name, created_at, id)
    WHERE enabled;

CREATE INDEX notifications_rules_updated_idx ON notifications_rules (updated_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS notifications_rules;
