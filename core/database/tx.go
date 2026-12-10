package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBTX is the subset of pgx used by repositories. Both a pool and a transaction
// implement it, so the same repository works with and without an explicit
// transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var (
	_ DBTX = (*pgxpool.Pool)(nil)
	_ DBTX = (pgx.Tx)(nil)
)

// TxManager starts transactions on the application pool. The transaction
// boundary belongs to the application use case that needs atomicity, not to
// HTTP middleware.
type TxManager struct {
	pool *pgxpool.Pool
}

// NewTxManager builds a transaction manager for pool.
func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
}

// InTx runs fn inside a transaction and commits when fn returns nil. Any error
// or panic triggers a rollback. The transaction is rolled back with a context
// that is not canceled, so a cancelled request still releases the connection.
func (m *TxManager) InTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) (err error) {
	if m == nil || m.pool == nil {
		return fmt.Errorf("database: transaction manager is not initialized")
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("database: begin transaction: %w", err)
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		if rollbackErr := tx.Rollback(context.WithoutCancel(ctx)); rollbackErr != nil && rollbackErr != pgx.ErrTxClosed {
			// Keep the original error; attach the rollback failure only when
			// there is no more important error to report.
			if err == nil {
				err = fmt.Errorf("database: rollback transaction: %w", rollbackErr)
			}
		}
	}()

	if err := fn(ctx, tx); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("database: commit transaction: %w", err)
	}
	committed = true
	return nil
}
