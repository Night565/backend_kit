-- +goose Up
CREATE TABLE seo_redirects (
    id uuid PRIMARY KEY,
    from_path text NOT NULL,
    to_path text NOT NULL,
    match_type text NOT NULL DEFAULT 'exact',
    status_code smallint NOT NULL DEFAULT 301,
    enabled boolean NOT NULL DEFAULT true,
    version bigint NOT NULL DEFAULT 1,
    created_by uuid NULL,
    updated_by uuid NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT seo_redirects_from_path_check CHECK (
        char_length(from_path) BETWEEN 1 AND 2048
        AND from_path LIKE '/%'
        AND from_path NOT LIKE '//%'
        AND position('//' in from_path) = 0
        AND position('?' in from_path) = 0
        AND position('#' in from_path) = 0
        AND position(chr(92) in from_path) = 0
        AND from_path !~ '[[:cntrl:]]'
    ),
    CONSTRAINT seo_redirects_to_path_check CHECK (
        char_length(to_path) BETWEEN 1 AND 2048
        AND to_path !~ '[[:cntrl:]]'
        AND position(chr(92) in to_path) = 0
        AND (to_path LIKE '/%' OR to_path ~ '^https?://[^/]+')
        AND to_path NOT LIKE '//%'
    ),
    CONSTRAINT seo_redirects_match_type_check CHECK (match_type IN ('exact', 'prefix')),
    CONSTRAINT seo_redirects_prefix_check CHECK (
        match_type <> 'prefix' OR from_path = '/' OR right(from_path, 1) = '/'
    ),
    CONSTRAINT seo_redirects_prefix_target_check CHECK (
        match_type <> 'prefix' OR (position('?' in to_path) = 0 AND position('#' in to_path) = 0)
    ),
    CONSTRAINT seo_redirects_status_code_check CHECK (status_code IN (301, 302, 307, 308)),
    CONSTRAINT seo_redirects_version_check CHECK (version > 0)
);

CREATE UNIQUE INDEX seo_redirects_match_from_idx ON seo_redirects (match_type, from_path);
CREATE INDEX seo_redirects_lookup_idx ON seo_redirects (from_path) WHERE enabled;
CREATE INDEX seo_redirects_created_idx ON seo_redirects (created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS seo_redirects;
