package idempotencypg

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/httpx"
)

const DefaultTable = "http_idempotency"

type Config struct {
	Table string
}

type Store struct {
	db    database.DBTX
	table string
}

func New(db database.DBTX, cfg Config) (*Store, error) {
	if db == nil {
		return nil, fmt.Errorf("idempotencypg: database handle is required")
	}
	table := cfg.Table
	if table == "" {
		table = DefaultTable
	}
	if !validTableName(table) {
		return nil, fmt.Errorf("idempotencypg: invalid table name %q", table)
	}
	return &Store{db: db, table: table}, nil
}

func (s *Store) Begin(ctx context.Context, key, fingerprint string, ttl time.Duration) (httpx.IdempotencyRecord, bool, error) {
	attempt, err := newAttemptID()
	if err != nil {
		return httpx.IdempotencyRecord{}, false, err
	}

	query := s.query(`
INSERT INTO %s (key, fingerprint, attempt, in_progress, expires_at)
VALUES ($1, $2, $3, true, now() + ($4::double precision * interval '1 second'))
ON CONFLICT (key) DO UPDATE SET
    fingerprint = EXCLUDED.fingerprint,
    attempt = EXCLUDED.attempt,
    in_progress = true,
    status = NULL,
    header = NULL,
    body = NULL,
    expires_at = EXCLUDED.expires_at
WHERE %s.expires_at <= now()
RETURNING fingerprint, attempt, in_progress, status, header, body, expires_at`)

	record, err := scanRecord(s.db.QueryRow(ctx, query, key, fingerprint, attempt, ttl.Seconds()))
	if err == nil {
		return record, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return httpx.IdempotencyRecord{}, false, fmt.Errorf("idempotencypg: begin: %w", err)
	}

	existing, err := s.get(ctx, key)
	if err != nil {
		return httpx.IdempotencyRecord{}, false, err
	}
	return existing, false, nil
}

func (s *Store) Complete(ctx context.Context, key string, record httpx.IdempotencyRecord, ttl time.Duration) error {
	header, err := json.Marshal(record.Header)
	if err != nil {
		return fmt.Errorf("idempotencypg: encode header: %w", err)
	}

	query := s.query(`
UPDATE %s
SET in_progress = false,
    status = $4,
    header = $5::jsonb,
    body = $6,
    expires_at = now() + ($7::double precision * interval '1 second')
WHERE key = $1 AND fingerprint = $2 AND attempt = $3 AND in_progress = true`)

	tag, err := s.db.Exec(ctx, query, key, record.Fingerprint, record.Attempt, record.Status, string(header), record.Body, ttl.Seconds())
	if err != nil {
		return fmt.Errorf("idempotencypg: complete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("idempotencypg: complete: record %q is missing or already completed", key)
	}
	return nil
}

func (s *Store) Abort(ctx context.Context, key, attempt string) error {
	query := s.query(`DELETE FROM %s WHERE key = $1 AND attempt = $2 AND in_progress = true`)
	if _, err := s.db.Exec(ctx, query, key, attempt); err != nil {
		return fmt.Errorf("idempotencypg: abort: %w", err)
	}
	return nil
}

func (s *Store) DeleteExpired(ctx context.Context, limit int) (int64, error) {
	if limit <= 0 {
		limit = 1000
	}
	query := s.query(`
DELETE FROM %s
WHERE key IN (
    SELECT key FROM %s WHERE expires_at <= now() ORDER BY expires_at LIMIT $1
)`)
	tag, err := s.db.Exec(ctx, query, limit)
	if err != nil {
		return 0, fmt.Errorf("idempotencypg: delete expired: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (s *Store) PurgeExpired(ctx context.Context, batchSize int) (int64, error) {
	if batchSize <= 0 {
		batchSize = 1000
	}
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		deleted, err := s.DeleteExpired(ctx, batchSize)
		if err != nil {
			return total, err
		}
		total += deleted
		if deleted < int64(batchSize) {
			return total, nil
		}
	}
}

func (s *Store) get(ctx context.Context, key string) (httpx.IdempotencyRecord, error) {
	query := s.query(`SELECT fingerprint, attempt, in_progress, status, header, body, expires_at FROM %s WHERE key = $1`)
	record, err := scanRecord(s.db.QueryRow(ctx, query, key))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.IdempotencyRecord{}, fmt.Errorf("idempotencypg: record %q disappeared", key)
		}
		return httpx.IdempotencyRecord{}, fmt.Errorf("idempotencypg: get: %w", err)
	}
	return record, nil
}

func (s *Store) query(template string) string {
	count := strings.Count(template, "%s")
	args := make([]any, count)
	for i := range args {
		args[i] = s.table
	}
	return fmt.Sprintf(template, args...)
}

func scanRecord(row pgx.Row) (httpx.IdempotencyRecord, error) {
	var (
		record    httpx.IdempotencyRecord
		status    pgtype.Int4
		headerRaw []byte
		body      []byte
	)

	if err := row.Scan(
		&record.Fingerprint,
		&record.Attempt,
		&record.InProgress,
		&status,
		&headerRaw,
		&body,
		&record.ExpiresAt,
	); err != nil {
		return httpx.IdempotencyRecord{}, err
	}

	if status.Valid {
		record.Status = int(status.Int32)
	}
	if len(headerRaw) > 0 {
		if err := json.Unmarshal(headerRaw, &record.Header); err != nil {
			return httpx.IdempotencyRecord{}, fmt.Errorf("idempotencypg: decode header: %w", err)
		}
	}
	if len(body) > 0 {
		record.Body = append([]byte(nil), body...)
	}
	return record, nil
}

func newAttemptID() (string, error) {
	var buffer [16]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return "", fmt.Errorf("idempotencypg: generate attempt: %w", err)
	}
	return hex.EncodeToString(buffer[:]), nil
}

func validTableName(table string) bool {
	if len(table) == 0 || len(table) > 129 {
		return false
	}
	parts := strings.Split(table, ".")
	if len(parts) > 2 {
		return false
	}
	for _, part := range parts {
		if part == "" || len(part) > 63 {
			return false
		}
		if !isIdentifier(part) {
			return false
		}
	}
	return true
}

func isIdentifier(value string) bool {
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' {
			continue
		}
		if i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}
