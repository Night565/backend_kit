package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
)

type Store struct {
	db database.DBTX
	tx *database.TxManager
}

func NewStore(pool *pgxpool.Pool) (*Store, error) {
	if pool == nil {
		return nil, fmt.Errorf("postgres: pool is required")
	}
	return &Store{
		db: pool,
		tx: database.NewTxManager(pool),
	}, nil
}

func (s *Store) Users() ports.UserRepository {
	return &userRepository{db: s.db}
}

func (s *Store) Sessions() ports.SessionRepository {
	return &sessionRepository{db: s.db}
}

func (s *Store) PasswordResets() ports.PasswordResetRepository {
	return &passwordResetRepository{db: s.db}
}

func (s *Store) InTx(ctx context.Context, fn func(context.Context, ports.Store) error) error {
	if s.tx == nil {
		return fmt.Errorf("postgres: nested transactions are not supported")
	}

	return s.tx.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return fn(ctx, &Store{db: tx})
	})
}

var _ ports.Store = (*Store)(nil)
