package database

import (
	"database/sql"
	"fmt"
	"strings"

	// Register the pgx stdlib driver for tools that require database/sql,
	// notably the migration runner.
	_ "github.com/jackc/pgx/v5/stdlib"
)

// OpenSQL opens a database/sql handle backed by pgx. It exists for tooling such
// as migrations; application code should use Open and the pgxpool instead.
func OpenSQL(dsn string) (*sql.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("database: dsn is required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("database: open sql: %w", err)
	}
	return db, nil
}
