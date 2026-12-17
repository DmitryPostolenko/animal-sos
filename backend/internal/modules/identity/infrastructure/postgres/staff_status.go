package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type AccountStatus struct{ tx pgx.Tx }

func BindAccountStatus(tx pgx.Tx) AccountStatus { return AccountStatus{tx: tx} }

func (s AccountStatus) ChangeAccountStatus(ctx context.Context, p contract.AccountStatusChange) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.identity_accounts SET status=$2,
				suspension_region_id=CASE WHEN $2='suspended' THEN $3::uuid END WHERE id=$1`, pgtype.UUID(p.AccountID), p.Status, pgtype.UUID(p.RegionID))
	return err
}

func (s AccountStatus) LockModerationAccount(ctx context.Context, id value.ID) (contract.LockedModerationAccount, error) {
	row := s.tx.QueryRow(ctx, `SELECT id,status,display_name,nullif(locale,''),created_at
		FROM public.identity_accounts WHERE id=$1 FOR NO KEY UPDATE`, pgtype.UUID(id))
	var out contract.LockedModerationAccount
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.Status, &out.DisplayName, &out.Locale, &out.CreatedAt)
	return out, dbtx.Result(err)
}
