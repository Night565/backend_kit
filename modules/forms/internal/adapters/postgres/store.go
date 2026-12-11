package postgres

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
)

type Store struct {
	db database.DBTX
}

func NewStore(pool *pgxpool.Pool) (*Store, error) {
	if pool == nil {
		return nil, fmt.Errorf("postgres: pool is required")
	}
	return &Store{db: pool}, nil
}

func (s *Store) Forms() ports.FormRepository {
	return &formRepository{db: s.db}
}

func (s *Store) Submissions() ports.SubmissionRepository {
	return &submissionRepository{db: s.db}
}

var _ ports.Store = (*Store)(nil)
