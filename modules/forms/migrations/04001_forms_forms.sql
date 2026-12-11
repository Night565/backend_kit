-- +goose Up
CREATE TABLE forms_forms (
    id uuid PRIMARY KEY,
    slug text NOT NULL,
    title text NOT NULL,
    description text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'draft',
    fields jsonb NOT NULL,
    settings jsonb NOT NULL DEFAULT '{}'::jsonb,
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT forms_forms_slug_check CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$'),
    CONSTRAINT forms_forms_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT forms_forms_description_check CHECK (char_length(description) <= 2000),
    CONSTRAINT forms_forms_status_check CHECK (status IN ('draft', 'active', 'archived')),
    CONSTRAINT forms_forms_fields_check CHECK (jsonb_typeof(fields) = 'array'),
    CONSTRAINT forms_forms_settings_check CHECK (jsonb_typeof(settings) = 'object'),
    CONSTRAINT forms_forms_version_check CHECK (version > 0)
);

CREATE UNIQUE INDEX forms_forms_slug_idx ON forms_forms (slug);
CREATE INDEX forms_forms_updated_idx ON forms_forms (updated_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS forms_forms;
