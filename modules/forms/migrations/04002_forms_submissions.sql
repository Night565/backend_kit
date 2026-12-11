-- +goose Up
CREATE TABLE forms_submissions (
    id uuid PRIMARY KEY,
    form_id uuid NOT NULL REFERENCES forms_forms (id),
    form_slug text NOT NULL,
    form_title text NOT NULL,
    form_version bigint NOT NULL,
    schema_snapshot jsonb NOT NULL,
    data jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL DEFAULT 'new',
    source_url text NOT NULL DEFAULT '',
    user_agent text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    deleted_at timestamptz,
    CONSTRAINT forms_submissions_form_version_check CHECK (form_version > 0),
    CONSTRAINT forms_submissions_schema_check CHECK (jsonb_typeof(schema_snapshot) = 'array'),
    CONSTRAINT forms_submissions_data_check CHECK (jsonb_typeof(data) = 'object'),
    CONSTRAINT forms_submissions_status_check CHECK (status IN ('new', 'read', 'processed', 'spam')),
    CONSTRAINT forms_submissions_source_check CHECK (char_length(source_url) <= 2048),
    CONSTRAINT forms_submissions_user_agent_check CHECK (char_length(user_agent) <= 512),
    CONSTRAINT forms_submissions_version_check CHECK (version > 0)
);

CREATE INDEX forms_submissions_form_created_idx
    ON forms_submissions (form_id, created_at DESC, id DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX forms_submissions_form_status_idx
    ON forms_submissions (form_id, status, created_at DESC, id DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX forms_submissions_created_idx
    ON forms_submissions (created_at, id);

CREATE INDEX forms_submissions_deleted_idx
    ON forms_submissions (deleted_at)
    WHERE deleted_at IS NOT NULL;

CREATE INDEX forms_submissions_spam_idx
    ON forms_submissions (created_at, id)
    WHERE status = 'spam';

-- +goose Down
DROP TABLE IF EXISTS forms_submissions;
