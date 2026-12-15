package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ErasureGrants struct{ tx pgx.Tx }

func BindErasureGrants(tx pgx.Tx) ErasureGrants { return ErasureGrants{tx: tx} }

func (s ErasureGrants) RevokeAccountGrants(ctx context.Context, account value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.staff_grants SET revoked_at=clock_timestamp() WHERE account_id=$1 AND revoked_at IS NULL`, pgtype.UUID(account))
	return err
}
