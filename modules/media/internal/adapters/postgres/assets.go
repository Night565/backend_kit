package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

const assetColumns = `id, owner_id, visibility, mime, size_bytes, width, height, checksum,
	original_name, alt, title, version, created_at, updated_at, deleted_at`

type assetRepository struct {
	db database.DBTX
}

func (r *assetRepository) Insert(ctx context.Context, asset domain.Asset, variants []domain.Variant) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO media_assets (`+assetColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		asset.ID, asset.OwnerID, asset.Visibility.String(), asset.MIME, asset.SizeBytes,
		asset.Width, asset.Height, asset.Checksum, asset.OriginalName, asset.Alt, asset.Title,
		asset.Version, asset.CreatedAt, asset.UpdatedAt, asset.DeletedAt,
	)
	if err != nil {
		return fmt.Errorf("postgres: insert asset: %w", err)
	}

	for _, variant := range variants {
		if _, err := r.db.Exec(ctx, `
			INSERT INTO media_variants
				(asset_id, name, mime, size_bytes, width, height, checksum, storage_key, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			variant.AssetID, variant.Name, variant.MIME, variant.SizeBytes,
			variant.Width, variant.Height, variant.Checksum, variant.StorageKey, variant.CreatedAt,
		); err != nil {
			return fmt.Errorf("postgres: insert asset variant: %w", err)
		}
	}
	return nil
}

func (r *assetRepository) Get(ctx context.Context, id uuid.UUID) (domain.Asset, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+assetColumns+`
		FROM media_assets
		WHERE id = $1 AND deleted_at IS NULL`, id)

	asset, err := scanAsset(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Asset{}, ports.ErrNotFound
		}
		return domain.Asset{}, fmt.Errorf("postgres: get asset: %w", err)
	}
	variants, err := r.variants(ctx, id)
	if err != nil {
		return domain.Asset{}, err
	}
	asset.Variants = variants
	return asset, nil
}

func (r *assetRepository) List(ctx context.Context, filter ports.ListFilter) ([]domain.Asset, error) {
	query := strings.Builder{}
	query.WriteString(`SELECT ` + assetColumns + ` FROM media_assets WHERE deleted_at IS NULL`)

	args := make([]any, 0, 5)
	if filter.OwnerID != nil {
		args = append(args, *filter.OwnerID)
		fmt.Fprintf(&query, " AND owner_id = $%d", len(args))
	}
	if filter.Visibility != "" {
		args = append(args, filter.Visibility.String())
		fmt.Fprintf(&query, " AND visibility = $%d", len(args))
	}
	if filter.Cursor != uuid.Nil {
		args = append(args, filter.Cursor)
		fmt.Fprintf(&query, " AND id < $%d", len(args))
	}
	query.WriteString(" ORDER BY id DESC")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d", len(args))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list assets: %w", err)
	}
	defer rows.Close()

	assets := make([]domain.Asset, 0, filter.Limit)
	for rows.Next() {
		asset, err := scanAsset(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan asset: %w", err)
		}
		assets = append(assets, asset)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate assets: %w", err)
	}
	rows.Close()
	for index := range assets {
		variants, err := r.variants(ctx, assets[index].ID)
		if err != nil {
			return nil, err
		}
		assets[index].Variants = variants
	}
	return assets, nil
}

func (r *assetRepository) UpdateMetadata(ctx context.Context, id uuid.UUID, expectedVersion int64, update ports.MetadataUpdate, at time.Time) (domain.Asset, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE media_assets
		SET alt = $3, title = $4, visibility = $5, version = version + 1, updated_at = $6
		WHERE id = $1 AND version = $2 AND deleted_at IS NULL
		RETURNING `+assetColumns,
		id, expectedVersion, update.Alt, update.Title, update.Visibility.String(), at,
	)
	asset, err := scanAsset(row)
	if err != nil {
		if database.IsNotFound(err) {
			var exists bool
			if checkErr := r.db.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM media_assets WHERE id = $1 AND deleted_at IS NULL)`, id,
			).Scan(&exists); checkErr != nil {
				return domain.Asset{}, fmt.Errorf("postgres: check asset existence: %w", checkErr)
			}
			if exists {
				return domain.Asset{}, ports.ErrConflict
			}
			return domain.Asset{}, ports.ErrNotFound
		}
		return domain.Asset{}, fmt.Errorf("postgres: update asset metadata: %w", err)
	}
	variants, err := r.variants(ctx, id)
	if err != nil {
		return domain.Asset{}, err
	}
	asset.Variants = variants
	return asset, nil
}

func (r *assetRepository) SoftDelete(ctx context.Context, id uuid.UUID, at time.Time) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE media_assets
		SET deleted_at = $2, updated_at = $2
		WHERE id = $1 AND deleted_at IS NULL`, id, at)
	if err != nil {
		return false, fmt.Errorf("postgres: soft delete asset: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *assetRepository) DeletedBefore(ctx context.Context, cutoff time.Time, limit int) ([]domain.Asset, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+assetColumns+`
		FROM media_assets
		WHERE deleted_at IS NOT NULL AND deleted_at < $1
		ORDER BY deleted_at
		LIMIT $2`, cutoff, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: list deleted assets: %w", err)
	}
	defer rows.Close()

	assets := make([]domain.Asset, 0, limit)
	for rows.Next() {
		asset, err := scanAsset(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan deleted asset: %w", err)
		}
		assets = append(assets, asset)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate deleted assets: %w", err)
	}
	rows.Close()
	for index := range assets {
		variants, err := r.variants(ctx, assets[index].ID)
		if err != nil {
			return nil, err
		}
		assets[index].Variants = variants
	}
	return assets, nil
}

func (r *assetRepository) HardDelete(ctx context.Context, id uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM media_assets WHERE id = $1`, id); err != nil {
		return fmt.Errorf("postgres: hard delete asset: %w", err)
	}
	return nil
}

func (r *assetRepository) InsertIntents(ctx context.Context, keys []string, at time.Time) error {
	if len(keys) == 0 {
		return nil
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO media_blob_intents (storage_key, created_at)
		SELECT unnest($1::text[]), $2
		ON CONFLICT (storage_key) DO NOTHING`, keys, at); err != nil {
		return fmt.Errorf("postgres: insert blob intents: %w", err)
	}
	return nil
}

func (r *assetRepository) DeleteIntents(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	if _, err := r.db.Exec(ctx, `DELETE FROM media_blob_intents WHERE storage_key = ANY($1::text[])`, keys); err != nil {
		return fmt.Errorf("postgres: delete blob intents: %w", err)
	}
	return nil
}

func (r *assetRepository) ExpiredIntents(ctx context.Context, before time.Time, limit int) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT storage_key
		FROM media_blob_intents
		WHERE created_at < $1
		ORDER BY created_at
		LIMIT $2`, before, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: list blob intents: %w", err)
	}
	defer rows.Close()

	keys := make([]string, 0, limit)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, fmt.Errorf("postgres: scan blob intent: %w", err)
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate blob intents: %w", err)
	}
	return keys, nil
}

func (r *assetRepository) variants(ctx context.Context, assetID uuid.UUID) ([]domain.Variant, error) {
	rows, err := r.db.Query(ctx, `
		SELECT asset_id, name, mime, size_bytes, width, height, checksum, storage_key, created_at
		FROM media_variants
		WHERE asset_id = $1
		ORDER BY name`, assetID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list asset variants: %w", err)
	}
	defer rows.Close()

	variants := make([]domain.Variant, 0, 3)
	for rows.Next() {
		var variant domain.Variant
		if err := rows.Scan(
			&variant.AssetID, &variant.Name, &variant.MIME, &variant.SizeBytes,
			&variant.Width, &variant.Height, &variant.Checksum, &variant.StorageKey, &variant.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("postgres: scan asset variant: %w", err)
		}
		variants = append(variants, variant)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate asset variants: %w", err)
	}
	return variants, nil
}

func scanAsset(row pgx.Row) (domain.Asset, error) {
	var (
		asset      domain.Asset
		visibility string
		deletedAt  *time.Time
	)
	if err := row.Scan(
		&asset.ID, &asset.OwnerID, &visibility, &asset.MIME, &asset.SizeBytes,
		&asset.Width, &asset.Height, &asset.Checksum, &asset.OriginalName, &asset.Alt,
		&asset.Title, &asset.Version, &asset.CreatedAt, &asset.UpdatedAt, &deletedAt,
	); err != nil {
		return domain.Asset{}, err
	}
	asset.Visibility = domain.Visibility(visibility)
	asset.DeletedAt = deletedAt
	return asset, nil
}

var _ ports.AssetRepository = (*assetRepository)(nil)
