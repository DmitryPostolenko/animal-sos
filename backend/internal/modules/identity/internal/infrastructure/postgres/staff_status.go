package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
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
