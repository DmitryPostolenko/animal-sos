package dbtx

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func SetLockTimeout(ctx context.Context, tx pgx.Tx) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "SET LOCAL lock_timeout = '1500ms'")
}
