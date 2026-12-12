package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func LockStaffAccount(ctx context.Context, tx pgx.Tx, accountID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT status FROM public.identity_accounts WHERE id = $1 FOR NO KEY UPDATE", accountID)
}

func ActiveRoles(ctx context.Context, tx pgx.Tx, accountID pgtype.UUID) (pgx.Rows, error) {
	return tx.Query(ctx, `
		SELECT role, region_id FROM public.staff_grants
		WHERE account_id = $1 AND revoked_at IS NULL
		ORDER BY role, region_id`, accountID)
}
