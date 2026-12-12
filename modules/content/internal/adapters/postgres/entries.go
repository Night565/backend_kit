package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
	"github.com/google/uuid"
)

const entryColumns = `e.id, e.type, e.slug, e.title, e.excerpt, e.blocks, e.seo,
	e.cover_asset_id, e.tags, e.featured, e.status, e.version,
	e.published_revision_id, e.published_slug, e.published_at,
	e.created_by, e.created_at, e.updated_at, e.archived_at`

type rowScanner interface {
	Scan(dest ...any) error
}

type entryRepository struct {
	db database.DBTX
}

func (r *entryRepository) Insert(ctx context.Context, entry domain.Entry) error {
	blocks, seo, err := encodeContent(entry.Blocks, entry.SEO)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO content_entries (
			id, type, slug, title, excerpt, blocks, seo, cover_asset_id, tags,
			featured, status, version, created_by, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		entry.ID, entry.Type.String(), entry.Slug, entry.Title, entry.Excerpt,
		string(blocks), string(seo), entry.CoverAssetID, entry.Tags, entry.Featured,
		entry.Status.String(), entry.Version, entry.CreatedBy, entry.CreatedAt, entry.UpdatedAt,
	)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return ports.ErrSlugTaken
		}
		return fmt.Errorf("postgres: insert content entry: %w", err)
	}
	return nil
}

func (r *entryRepository) Get(ctx context.Context, id uuid.UUID) (domain.Entry, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+entryColumns+`
		FROM content_entries e
		WHERE e.id = $1`, id)

	entry, err := scanEntry(row, nil)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Entry{}, ports.ErrNotFound
		}
		return domain.Entry{}, fmt.Errorf("postgres: get content entry: %w", err)
	}
	return r.hydrate(ctx, entry)
}

func (r *entryRepository) GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Entry, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+entryColumns+`
		FROM content_entries e
		WHERE e.id = $1
		FOR UPDATE`, id)

	entry, err := scanEntry(row, nil)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Entry{}, ports.ErrNotFound
		}
		return domain.Entry{}, fmt.Errorf("postgres: lock content entry: %w", err)
	}
	return entry, nil
}

func (r *entryRepository) List(ctx context.Context, filter ports.EntryListFilter) ([]domain.Entry, error) {
	query := strings.Builder{}
	query.WriteString(`
		SELECT ` + entryColumns + `,
			(e.published_revision_id IS NOT NULL AND
				(e.slug, e.title, e.excerpt, e.blocks, e.seo, e.cover_asset_id, e.tags, e.featured)
				IS DISTINCT FROM
				(r.slug, r.title, r.excerpt, r.blocks, r.seo, r.cover_asset_id, r.tags, r.featured)
			) AS has_unpublished_changes
		FROM content_entries e
		LEFT JOIN content_revisions r ON r.id = e.published_revision_id
		WHERE e.type = $1
			AND (
				($2 = '' AND e.status <> 'archived')
				OR ($2 = 'draft' AND e.status = 'draft')
				OR ($2 = 'scheduled' AND e.status = 'published' AND e.published_at > $3)
				OR ($2 = 'published' AND e.status = 'published' AND e.published_at <= $3)
				OR ($2 = 'archived' AND e.status = 'archived')
			)`)

	args := []any{filter.Type.String(), string(filter.Status), filter.Now}
	if filter.Tag != "" {
		args = append(args, filter.Tag)
		fmt.Fprintf(&query, " AND $%d = ANY(e.tags)", len(args))
	}
	if filter.Featured != nil {
		args = append(args, *filter.Featured)
		fmt.Fprintf(&query, " AND e.featured = $%d", len(args))
	}
	if !filter.Cursor.UpdatedAt.IsZero() {
		args = append(args, filter.Cursor.UpdatedAt, filter.Cursor.ID)
		fmt.Fprintf(&query, " AND (e.updated_at, e.id) < ($%d, $%d)", len(args)-1, len(args))
	}
	query.WriteString(" ORDER BY e.updated_at DESC, e.id DESC")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d", len(args))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list content entries: %w", err)
	}
	defer rows.Close()

	entries := make([]domain.Entry, 0, filter.Limit)
	for rows.Next() {
		var changed bool
		entry, err := scanEntry(rows, &changed)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan content entry: %w", err)
		}
		entry.HasUnpublishedChanges = changed
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate content entries: %w", err)
	}
	return entries, nil
}

func (r *entryRepository) UpdateDraft(ctx context.Context, id uuid.UUID, expectedVersion int64, draft domain.Draft, at time.Time) (domain.Entry, error) {
	blocks, seo, err := encodeContent(draft.Blocks, draft.SEO)
	if err != nil {
		return domain.Entry{}, err
	}
	row := r.db.QueryRow(ctx, `
		UPDATE content_entries e
		SET slug = $2, title = $3, excerpt = $4, blocks = $5, seo = $6,
			cover_asset_id = $7, tags = $8, featured = $9,
			version = version + 1, updated_at = $10
		WHERE e.id = $1 AND e.version = $11 AND e.status <> 'archived'
		RETURNING `+entryColumns,
		id, draft.Slug, draft.Title, draft.Excerpt, string(blocks), string(seo),
		draft.CoverAssetID, draft.Tags, draft.Featured, at, expectedVersion,
	)
	updated, err := scanEntry(row, nil)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return domain.Entry{}, ports.ErrSlugTaken
		}
		if database.IsNotFound(err) {
			return domain.Entry{}, r.missingOrConflict(ctx, id)
		}
		return domain.Entry{}, fmt.Errorf("postgres: update content entry: %w", err)
	}
	return r.hydrate(ctx, updated)
}

func (r *entryRepository) MarkPublished(ctx context.Context, id uuid.UUID, expectedVersion int64, revisionID uuid.UUID, slug string, publishedAt, at time.Time) (domain.Entry, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE content_entries e
		SET status = 'published', published_revision_id = $2, published_slug = $3,
			published_at = $4, archived_at = NULL,
			version = version + 1, updated_at = $5
		WHERE e.id = $1 AND e.version = $6 AND e.status <> 'archived'
		RETURNING `+entryColumns,
		id, revisionID, slug, publishedAt, at, expectedVersion,
	)
	updated, err := scanEntry(row, nil)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return domain.Entry{}, ports.ErrPublishedSlugTaken
		}
		if database.IsNotFound(err) {
			return domain.Entry{}, r.missingOrConflict(ctx, id)
		}
		return domain.Entry{}, fmt.Errorf("postgres: publish content entry: %w", err)
	}
	return r.hydrate(ctx, updated)
}

func (r *entryRepository) ClearPublication(ctx context.Context, id uuid.UUID, expectedVersion int64, status domain.Status, at time.Time) (domain.Entry, error) {
	var archivedAt *time.Time
	if status == domain.StatusArchived {
		archivedAt = &at
	}
	row := r.db.QueryRow(ctx, `
		UPDATE content_entries e
		SET status = $2, published_revision_id = NULL, published_slug = NULL,
			published_at = NULL, archived_at = $3,
			version = version + 1, updated_at = $4
		WHERE e.id = $1 AND e.version = $5
		RETURNING `+entryColumns,
		id, status.String(), archivedAt, at, expectedVersion,
	)
	updated, err := scanEntry(row, nil)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Entry{}, r.missingOrConflict(ctx, id)
		}
		return domain.Entry{}, fmt.Errorf("postgres: clear content publication: %w", err)
	}
	return r.hydrate(ctx, updated)
}

func (r *entryRepository) Unarchive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Entry, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE content_entries e
		SET status = 'draft', archived_at = NULL,
			version = version + 1, updated_at = $2
		WHERE e.id = $1 AND e.version = $3 AND e.status = 'archived'
		RETURNING `+entryColumns,
		id, at, expectedVersion,
	)
	updated, err := scanEntry(row, nil)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Entry{}, r.missingOrConflict(ctx, id)
		}
		return domain.Entry{}, fmt.Errorf("postgres: unarchive content entry: %w", err)
	}
	return r.hydrate(ctx, updated)
}

func (r *entryRepository) GetPublished(ctx context.Context, entryType domain.EntryType, slug string, now time.Time) (domain.PublishedEntry, error) {
	row := r.db.QueryRow(ctx, `
		SELECT e.id, e.type, e.published_at,
			r.id, r.entry_id, r.revision, r.slug, r.title, r.excerpt, r.blocks, r.seo,
			r.cover_asset_id, r.tags, r.featured, r.created_by, r.created_at
		FROM content_entries e
		JOIN content_revisions r ON r.id = e.published_revision_id
		WHERE e.type = $1 AND e.published_slug = $2
			AND e.status = 'published' AND e.published_at <= $3`,
		entryType.String(), slug, now,
	)
	entry, err := scanPublishedEntry(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.PublishedEntry{}, ports.ErrNotFound
		}
		return domain.PublishedEntry{}, fmt.Errorf("postgres: get published content entry: %w", err)
	}
	return entry, nil
}

func (r *entryRepository) ListPublished(ctx context.Context, filter ports.PublishedListFilter) ([]domain.PublishedEntry, error) {
	query := strings.Builder{}
	query.WriteString(`
		SELECT e.id, e.type, e.published_at,
			r.id, r.entry_id, r.revision, r.slug, r.title, r.excerpt, r.blocks, r.seo,
			r.cover_asset_id, r.tags, r.featured, r.created_by, r.created_at
		FROM content_entries e
		JOIN content_revisions r ON r.id = e.published_revision_id
		WHERE e.type = $1 AND e.status = 'published' AND e.published_at <= $2`)

	args := []any{filter.Type.String(), filter.Now}
	if filter.Tag != "" {
		args = append(args, filter.Tag)
		fmt.Fprintf(&query, " AND $%d = ANY(r.tags)", len(args))
	}
	if filter.Featured != nil {
		args = append(args, *filter.Featured)
		fmt.Fprintf(&query, " AND r.featured = $%d", len(args))
	}
	if !filter.Cursor.PublishedAt.IsZero() {
		args = append(args, filter.Cursor.PublishedAt, filter.Cursor.ID)
		fmt.Fprintf(&query, " AND (e.published_at, e.id) < ($%d, $%d)", len(args)-1, len(args))
	}
	query.WriteString(" ORDER BY e.published_at DESC, e.id DESC")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d", len(args))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list published content entries: %w", err)
	}
	defer rows.Close()

	entries := make([]domain.PublishedEntry, 0, filter.Limit)
	for rows.Next() {
		entry, err := scanPublishedEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan published content entry: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate published content entries: %w", err)
	}
	return entries, nil
}

func (r *entryRepository) ListPublishedRefs(ctx context.Context, filter ports.PublishedRefFilter) ([]ports.PublishedRef, error) {
	query := strings.Builder{}
	query.WriteString(`
		SELECT e.id, e.type, e.published_slug, e.published_at,
			COALESCE((r.seo->>'noindex')::boolean, false)
		FROM content_entries e
		JOIN content_revisions r ON r.id = e.published_revision_id
		WHERE e.status = 'published' AND e.published_at <= $1`)

	args := []any{filter.Now}
	if !filter.Cursor.PublishedAt.IsZero() {
		args = append(args, filter.Cursor.PublishedAt, filter.Cursor.ID)
		fmt.Fprintf(&query, " AND (e.published_at, e.id) > ($%d, $%d)", len(args)-1, len(args))
	}
	query.WriteString(" ORDER BY e.published_at, e.id")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d", len(args))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list published content refs: %w", err)
	}
	defer rows.Close()

	refs := make([]ports.PublishedRef, 0, filter.Limit)
	for rows.Next() {
		var (
			ref  ports.PublishedRef
			kind string
		)
		if err := rows.Scan(&ref.EntryID, &kind, &ref.Slug, &ref.PublishedAt, &ref.NoIndex); err != nil {
			return nil, fmt.Errorf("postgres: scan published content ref: %w", err)
		}
		ref.Type = domain.EntryType(kind)
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate published content refs: %w", err)
	}
	return refs, nil
}

func (r *entryRepository) PurgeArchived(ctx context.Context, olderThan time.Time, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM content_entries
		WHERE id IN (
			SELECT id FROM content_entries
			WHERE status = 'archived' AND archived_at < $1
			ORDER BY archived_at
			LIMIT $2
		)`, olderThan, limit)
	if err != nil {
		return 0, fmt.Errorf("postgres: purge archived content entries: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *entryRepository) hydrate(ctx context.Context, entry domain.Entry) (domain.Entry, error) {
	if entry.PublishedRevisionID == nil {
		return entry, nil
	}
	revision, err := (&revisionRepository{db: r.db}).Get(ctx, entry.ID, *entry.PublishedRevisionID)
	if err != nil {
		return domain.Entry{}, fmt.Errorf("postgres: hydrate published content revision: %w", err)
	}
	entry.Published = &revision
	return entry, nil
}

func (r *entryRepository) missingOrConflict(ctx context.Context, id uuid.UUID) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM content_entries WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check content entry existence: %w", err)
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

func scanEntry(scanner rowScanner, changed *bool) (domain.Entry, error) {
	var (
		entry         domain.Entry
		entryType     string
		status        string
		blocksRaw     []byte
		seoRaw        []byte
		publishedSlug *string
	)
	destinations := []any{
		&entry.ID, &entryType, &entry.Slug, &entry.Title, &entry.Excerpt,
		&blocksRaw, &seoRaw, &entry.CoverAssetID, &entry.Tags, &entry.Featured,
		&status, &entry.Version, &entry.PublishedRevisionID, &publishedSlug,
		&entry.PublishedAt, &entry.CreatedBy, &entry.CreatedAt, &entry.UpdatedAt,
		&entry.ArchivedAt,
	}
	if changed != nil {
		destinations = append(destinations, changed)
	}
	if err := scanner.Scan(destinations...); err != nil {
		return domain.Entry{}, err
	}
	entry.Type = domain.EntryType(entryType)
	entry.Status = domain.Status(status)
	if publishedSlug != nil {
		entry.PublishedSlug = *publishedSlug
	}
	if err := json.Unmarshal(blocksRaw, &entry.Blocks); err != nil {
		return domain.Entry{}, fmt.Errorf("postgres: decode content blocks: %w", err)
	}
	if err := json.Unmarshal(seoRaw, &entry.SEO); err != nil {
		return domain.Entry{}, fmt.Errorf("postgres: decode content seo: %w", err)
	}
	if entry.Tags == nil {
		entry.Tags = []string{}
	}
	return entry, nil
}

func scanPublishedEntry(scanner rowScanner) (domain.PublishedEntry, error) {
	var (
		entry     domain.PublishedEntry
		entryType string
		blocksRaw []byte
		seoRaw    []byte
	)
	err := scanner.Scan(
		&entry.EntryID, &entryType, &entry.PublishedAt,
		&entry.Revision.ID, &entry.Revision.EntryID, &entry.Revision.Number,
		&entry.Revision.Slug, &entry.Revision.Title, &entry.Revision.Excerpt,
		&blocksRaw, &seoRaw, &entry.Revision.CoverAssetID, &entry.Revision.Tags,
		&entry.Revision.Featured, &entry.Revision.CreatedBy, &entry.Revision.CreatedAt,
	)
	if err != nil {
		return domain.PublishedEntry{}, err
	}
	entry.Type = domain.EntryType(entryType)
	if err := json.Unmarshal(blocksRaw, &entry.Revision.Blocks); err != nil {
		return domain.PublishedEntry{}, fmt.Errorf("postgres: decode revision blocks: %w", err)
	}
	if err := json.Unmarshal(seoRaw, &entry.Revision.SEO); err != nil {
		return domain.PublishedEntry{}, fmt.Errorf("postgres: decode revision seo: %w", err)
	}
	if entry.Revision.Tags == nil {
		entry.Revision.Tags = []string{}
	}
	return entry, nil
}

func encodeContent(blocks []domain.Block, seo domain.SEO) ([]byte, []byte, error) {
	encodedBlocks, err := json.Marshal(blocks)
	if err != nil {
		return nil, nil, fmt.Errorf("postgres: encode content blocks: %w", err)
	}
	encodedSEO, err := json.Marshal(seo)
	if err != nil {
		return nil, nil, fmt.Errorf("postgres: encode content seo: %w", err)
	}
	return encodedBlocks, encodedSEO, nil
}

var _ ports.EntryRepository = (*entryRepository)(nil)
