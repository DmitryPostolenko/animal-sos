package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func LockDeletionAccount(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT a.id FROM public.identity_accounts a WHERE a.id=$1
				AND (a.status IN ('active','suspended') OR EXISTS
				  (SELECT 1 FROM public.deletion_jobs j WHERE j.account_id=a.id)) FOR NO KEY UPDATE`, id)
}

func LockDeletionCase(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT region_id,version FROM public.cases WHERE id=$1 FOR UPDATE", id)
}
