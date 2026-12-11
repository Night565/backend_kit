package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

const ruleColumns = `id, name, event_name, template_key, enabled, recipients,
	reply_to_path, version, created_at, updated_at`

type ruleRepository struct {
	db database.DBTX
}

func (r *ruleRepository) Insert(ctx context.Context, rule domain.Rule) error {
	recipients, err := json.Marshal(rule.Recipients)
	if err != nil {
		return fmt.Errorf("postgres: encode rule recipients: %w", err)
	}

	_, err = r.db.Exec(ctx, `
		INSERT INTO notifications_rules (`+ruleColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		rule.ID, rule.Name, rule.EventName, rule.TemplateKey, rule.Enabled,
		string(recipients), rule.ReplyToPath, rule.Version, rule.CreatedAt, rule.UpdatedAt,
	)
	if err != nil {
		if database.IsForeignKeyViolation(err) {
			return ports.ErrTemplateNotFound
		}
		return fmt.Errorf("postgres: insert rule: %w", err)
	}
	return nil
}

func (r *ruleRepository) Get(ctx context.Context, id uuid.UUID) (domain.Rule, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+ruleColumns+`
		FROM notifications_rules
		WHERE id = $1`, id)

	rule, err := scanRule(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Rule{}, ports.ErrNotFound
		}
		return domain.Rule{}, fmt.Errorf("postgres: get rule: %w", err)
	}
	return rule, nil
}

func (r *ruleRepository) List(ctx context.Context, filter ports.RuleListFilter) ([]domain.Rule, error) {
	query := strings.Builder{}
	query.WriteString(`SELECT ` + ruleColumns + ` FROM notifications_rules WHERE 1 = 1`)

	args := make([]any, 0, 5)
	if filter.EventName != "" {
		args = append(args, filter.EventName)
		fmt.Fprintf(&query, " AND event_name = $%d", len(args))
	}
	if filter.Enabled != nil {
		args = append(args, *filter.Enabled)
		fmt.Fprintf(&query, " AND enabled = $%d", len(args))
	}
	if !filter.Cursor.UpdatedAt.IsZero() {
		args = append(args, filter.Cursor.UpdatedAt, filter.Cursor.ID)
		fmt.Fprintf(&query, " AND (updated_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	query.WriteString(" ORDER BY updated_at DESC, id DESC")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d", len(args))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list rules: %w", err)
	}
	defer rows.Close()

	rules := make([]domain.Rule, 0, filter.Limit)
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan rule: %w", err)
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate rules: %w", err)
	}
	return rules, nil
}

func (r *ruleRepository) ListEnabledByEvent(ctx context.Context, eventName string) ([]domain.Rule, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+ruleColumns+`
		FROM notifications_rules
		WHERE event_name = $1 AND enabled
		ORDER BY created_at, id`, eventName)
	if err != nil {
		return nil, fmt.Errorf("postgres: list enabled rules: %w", err)
	}
	defer rows.Close()

	rules := make([]domain.Rule, 0, 4)
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan enabled rule: %w", err)
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate enabled rules: %w", err)
	}
	return rules, nil
}

func (r *ruleRepository) Update(ctx context.Context, rule domain.Rule, expectedVersion int64) (domain.Rule, error) {
	recipients, err := json.Marshal(rule.Recipients)
	if err != nil {
		return domain.Rule{}, fmt.Errorf("postgres: encode rule recipients: %w", err)
	}

	row := r.db.QueryRow(ctx, `
		UPDATE notifications_rules
		SET name = $3, event_name = $4, template_key = $5, enabled = $6,
		    recipients = $7, reply_to_path = $8, version = version + 1, updated_at = $9
		WHERE id = $1 AND version = $2
		RETURNING `+ruleColumns,
		rule.ID, expectedVersion, rule.Name, rule.EventName, rule.TemplateKey,
		rule.Enabled, string(recipients), rule.ReplyToPath, rule.UpdatedAt,
	)
	updated, err := scanRule(row)
	if err != nil {
		if database.IsForeignKeyViolation(err) {
			return domain.Rule{}, ports.ErrTemplateNotFound
		}
		if database.IsNotFound(err) {
			return domain.Rule{}, r.missingOrConflict(ctx, rule.ID)
		}
		return domain.Rule{}, fmt.Errorf("postgres: update rule: %w", err)
	}
	return updated, nil
}

func (r *ruleRepository) Delete(ctx context.Context, id uuid.UUID, expectedVersion int64) error {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM notifications_rules
		WHERE id = $1 AND version = $2`, id, expectedVersion)
	if err != nil {
		return fmt.Errorf("postgres: delete rule: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.missingOrConflict(ctx, id)
}

func (r *ruleRepository) missingOrConflict(ctx context.Context, id uuid.UUID) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications_rules WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check rule existence: %w", err)
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

func scanRule(row pgx.Row) (domain.Rule, error) {
	var (
		rule          domain.Rule
		recipientsRaw []byte
	)
	if err := row.Scan(
		&rule.ID, &rule.Name, &rule.EventName, &rule.TemplateKey, &rule.Enabled,
		&recipientsRaw, &rule.ReplyToPath, &rule.Version,
		&rule.CreatedAt, &rule.UpdatedAt,
	); err != nil {
		return domain.Rule{}, err
	}
	if err := json.Unmarshal(recipientsRaw, &rule.Recipients); err != nil {
		return domain.Rule{}, fmt.Errorf("decode rule recipients: %w", err)
	}
	return rule, nil
}

var _ ports.RuleRepository = (*ruleRepository)(nil)
