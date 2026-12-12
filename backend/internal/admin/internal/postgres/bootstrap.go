package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func LockRoleChanges(ctx context.Context, tx pgx.Tx) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('animal-sos:staff-role-changes', 0))")
}

func CheckBootstrap(ctx context.Context, tx pgx.Tx) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM public.staff_bootstrap)
		    OR EXISTS (SELECT 1 FROM public.staff_grants WHERE role = 'admin')`)
}

func FindOwner(ctx context.Context, tx pgx.Tx, email string) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT id FROM public.identity_accounts
		WHERE email = $1 AND status = 'active'
		FOR UPDATE`, email)
}

func GrantOwner(ctx context.Context, tx pgx.Tx, accountID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
		INSERT INTO public.staff_grants (account_id, role)
		VALUES ($1, 'admin') RETURNING id`, accountID)
}

func RecordBootstrap(ctx context.Context, tx pgx.Tx) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "INSERT INTO public.staff_bootstrap DEFAULT VALUES")
}
