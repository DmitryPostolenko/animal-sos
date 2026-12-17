package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) LockRoleChanges(ctx context.Context) error {
	_, err := s.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('animal-sos:staff-role-changes', 0))")
	return err
}

func (s Store) CheckBootstrap(ctx context.Context) (bool, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM public.staff_bootstrap)
		    OR EXISTS (SELECT 1 FROM public.staff_grants WHERE role = 'admin')`)
	var out bool
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) FindOwner(ctx context.Context, email string) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT id FROM public.identity_accounts
		WHERE email = $1 AND status = 'active'
		FOR UPDATE`, email)
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) GrantOwner(ctx context.Context, accountID value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `
		INSERT INTO public.staff_grants (account_id, role)
		VALUES ($1, 'admin') RETURNING id`, pgtype.UUID(accountID))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) RecordBootstrap(ctx context.Context) error {
	_, err := s.tx.Exec(ctx, "INSERT INTO public.staff_bootstrap DEFAULT VALUES")
	return err
}
