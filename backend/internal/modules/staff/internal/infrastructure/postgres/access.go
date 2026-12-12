package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) LockStaffAccount(ctx context.Context, accountID value.ID) (string, error) {
	row := s.tx.QueryRow(ctx, "SELECT status FROM public.identity_accounts WHERE id = $1 FOR NO KEY UPDATE", pgtype.UUID(accountID))
	var out string
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) ActiveRoles(ctx context.Context, accountID value.ID) ([]application.RoleScope, error) {
	rows, err := s.tx.Query(ctx, `
		SELECT role, region_id FROM public.staff_grants
		WHERE account_id = $1 AND revoked_at IS NULL
		ORDER BY role, region_id`, pgtype.UUID(accountID))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (application.RoleScope, error) {
		var out application.RoleScope
		err := row.Scan(&out.Role, (*pgtype.UUID)(&out.RegionID))
		return out, err
	})
}
