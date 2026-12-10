package database

import (
	stderrors "errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	sqlStateUniqueViolation     = "23505"
	sqlStateForeignKeyViolation = "23503"
	sqlStateNotNullViolation    = "23502"
	sqlStateCheckViolation      = "23514"
)

func SQLState(err error) string {
	var pgErr *pgconn.PgError
	if stderrors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func IsUniqueViolation(err error) bool {
	return SQLState(err) == sqlStateUniqueViolation
}

func IsForeignKeyViolation(err error) bool {
	return SQLState(err) == sqlStateForeignKeyViolation
}

func IsNotNullViolation(err error) bool {
	return SQLState(err) == sqlStateNotNullViolation
}

func IsCheckViolation(err error) bool {
	return SQLState(err) == sqlStateCheckViolation
}

func IsNotFound(err error) bool {
	return stderrors.Is(err, pgx.ErrNoRows)
}
