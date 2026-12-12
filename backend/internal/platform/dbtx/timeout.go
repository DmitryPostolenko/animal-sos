package dbtx

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func SetLockTimeout(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '1500ms'")
	return err
}
