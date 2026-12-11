package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

const revisionColumns = `r.id, r.entry_id, r.revision, r.slug, r.title, r.excerpt,
	r.blocks, r.seo, r.cover_asset_id, r.tags, r.featured, r.created_by, r.created_at`

type revisionRepository struct {
	db database.DBTX
}

func (r *revisionRepository) Insert(ctx context.Context, revision domain.Revision) (domain.Revision, error) {
	blocks, seo, err := encodeContent(revision.Blocks, revision.SEO)
	if err != nil {
		return domain.Revision{}, err
	}
	var number int
	err = r.db.QueryRow(ctx, `
		INSERT INTO content_revisions (
			id, entry_id, revision, slug, title, excerpt, blocks, seo,
			cover_asset_id, tags, featured, created_by, created_at
		)
		VALUES (
			$1, $2,
			(SELECT COALESCE(MAX(revision), 0) + 1 FROM content_revisions WHERE entry_id = $2),
			$3, $4, $5, $6, $7, $8, $9, $10, $11, $12
		)
		RETURNING revision`,
		revision.ID, revision.EntryID, revision.Slug, revision.Title, revision.Excerpt,
		string(blocks), string(seo), revision.CoverAssetID, revision.Tags, revision.Featured,
		revision.CreatedBy, revision.CreatedAt,
	).Scan(&number)
	if err != nil {
		return domain.Revision{}, fmt.Errorf("postgres: insert content revision: %w", err)
	}
	revision.Number = number
	return revision, nil
}

func (r *revisionRepository) Get(ctx context.Context, entryID, revisionID uuid.UUID) (domain.Revision, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+revisionColumns+`
		FROM content_revisions r
		WHERE r.entry_id = $1 AND r.id = $2`, entryID, revisionID)

	revision, err := scanRevision(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Revision{}, ports.ErrNotFound
		}
		return domain.Revision{}, fmt.Errorf("postgres: get content revision: %w", err)
	}
	return revision, nil
}

func (r *revisionRepository) List(ctx context.Context, filter ports.RevisionListFilter) ([]domain.Revision, error) {
	query := strings.Builder{}
	query.WriteString(`SELECT ` + revisionColumns + ` FROM content_revisions r WHERE r.entry_id = $1`)

	args := []any{filter.EntryID}
	if filter.Cursor.Number > 0 {
		args = append(args, filter.Cursor.Number)
		fmt.Fprintf(&query, " AND r.revision < $%d", len(args))
	}
	query.WriteString(" ORDER BY r.revision DESC")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d", len(args))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list content revisions: %w", err)
	}
	defer rows.Close()

	revisions := make([]domain.Revision, 0, filter.Limit)
	for rows.Next() {
		revision, err := scanRevision(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan content revision: %w", err)
		}
		revisions = append(revisions, revision)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate content revisions: %w", err)
	}
	return revisions, nil
}

func (r *revisionRepository) Trim(ctx context.Context, keep, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM content_revisions
		WHERE id IN (
			SELECT ranked.id FROM (
				SELECT r.id,
					row_number() OVER (PARTITION BY r.entry_id ORDER BY r.revision DESC) AS position
				FROM content_revisions r
			) ranked
			WHERE ranked.position > $1
				AND ranked.id NOT IN (
					SELECT published_revision_id
					FROM content_entries
					WHERE published_revision_id IS NOT NULL
				)
			LIMIT $2
		)`, keep, limit)
	if err != nil {
		return 0, fmt.Errorf("postgres: trim content revisions: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func scanRevision(scanner rowScanner) (domain.Revision, error) {
	var (
		revision  domain.Revision
		blocksRaw []byte
		seoRaw    []byte
	)
	err := scanner.Scan(
		&revision.ID, &revision.EntryID, &revision.Number, &revision.Slug,
		&revision.Title, &revision.Excerpt, &blocksRaw, &seoRaw,
		&revision.CoverAssetID, &revision.Tags, &revision.Featured,
		&revision.CreatedBy, &revision.CreatedAt,
	)
	if err != nil {
		return domain.Revision{}, err
	}
	if err := json.Unmarshal(blocksRaw, &revision.Blocks); err != nil {
		return domain.Revision{}, fmt.Errorf("postgres: decode revision blocks: %w", err)
	}
	if err := json.Unmarshal(seoRaw, &revision.SEO); err != nil {
		return domain.Revision{}, fmt.Errorf("postgres: decode revision seo: %w", err)
	}
	if revision.Tags == nil {
		revision.Tags = []string{}
	}
	return revision, nil
}

var _ ports.RevisionRepository = (*revisionRepository)(nil)
