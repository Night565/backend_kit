-- +goose Up
CREATE TABLE notifications_deliveries (
    id uuid PRIMARY KEY,
    rule_id uuid REFERENCES notifications_rules (id) ON DELETE SET NULL,
    rule_name text NOT NULL,
    event_name text NOT NULL,
    template_key text NOT NULL,
    template_version bigint NOT NULL,
    recipient text NOT NULL,
    recipient_name text NOT NULL DEFAULT '',
    reply_to text NOT NULL DEFAULT '',
    subject text NOT NULL,
    body_text text NOT NULL,
    body_html text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'pending',
    attempts integer NOT NULL DEFAULT 0,
    max_attempts integer NOT NULL,
    next_attempt_at timestamptz NOT NULL,
    locked_until timestamptz,
    last_error text NOT NULL DEFAULT '',
    dedupe_key text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    finished_at timestamptz,
    CONSTRAINT notifications_deliveries_rule_name_check CHECK (char_length(rule_name) BETWEEN 1 AND 200),
    CONSTRAINT notifications_deliveries_event_check CHECK (char_length(event_name) BETWEEN 1 AND 128),
    CONSTRAINT notifications_deliveries_template_key_check CHECK (char_length(template_key) BETWEEN 1 AND 64),
    CONSTRAINT notifications_deliveries_template_version_check CHECK (template_version > 0),
    CONSTRAINT notifications_deliveries_recipient_check CHECK (char_length(recipient) BETWEEN 3 AND 254),
    CONSTRAINT notifications_deliveries_recipient_name_check CHECK (char_length(recipient_name) <= 200),
    CONSTRAINT notifications_deliveries_reply_to_check CHECK (char_length(reply_to) <= 1024),
    CONSTRAINT notifications_deliveries_subject_check CHECK (char_length(subject) BETWEEN 1 AND 998),
    CONSTRAINT notifications_deliveries_text_check CHECK (octet_length(body_text) BETWEEN 1 AND 131072),
    CONSTRAINT notifications_deliveries_html_check CHECK (octet_length(body_html) <= 131072),
    CONSTRAINT notifications_deliveries_status_check CHECK (status IN ('pending', 'sending', 'sent', 'failed')),
    CONSTRAINT notifications_deliveries_attempts_check CHECK (attempts >= 0 AND max_attempts > 0),
    CONSTRAINT notifications_deliveries_last_error_check CHECK (char_length(last_error) <= 2000),
    CONSTRAINT notifications_deliveries_dedupe_check CHECK (dedupe_key IS NULL OR char_length(dedupe_key) <= 512),
    CONSTRAINT notifications_deliveries_finished_check CHECK (
        (status IN ('sent', 'failed')) = (finished_at IS NOT NULL)
    )
);

CREATE INDEX notifications_deliveries_pending_idx
    ON notifications_deliveries (next_attempt_at, id)
    WHERE status = 'pending';

CREATE INDEX notifications_deliveries_sending_idx
    ON notifications_deliveries (locked_until)
    WHERE status = 'sending';

CREATE INDEX notifications_deliveries_created_idx
    ON notifications_deliveries (created_at DESC, id DESC);

CREATE INDEX notifications_deliveries_rule_idx
    ON notifications_deliveries (rule_id, created_at DESC, id DESC);

CREATE UNIQUE INDEX notifications_deliveries_dedupe_idx
    ON notifications_deliveries (dedupe_key)
    WHERE dedupe_key IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS notifications_deliveries;
