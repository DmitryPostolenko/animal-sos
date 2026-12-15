package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ErasureStatus struct{ tx pgx.Tx }

func BindErasureStatus(tx pgx.Tx) ErasureStatus { return ErasureStatus{tx: tx} }

func (s ErasureStatus) MarkDeletionPending(ctx context.Context, account value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.identity_accounts SET status='deletion_pending',suspension_region_id=NULL WHERE id=$1`, pgtype.UUID(account))
	return err
}
