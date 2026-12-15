package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ErasureAccess struct{ tx pgx.Tx }

func BindErasureAccess(tx pgx.Tx) ErasureAccess { return ErasureAccess{tx: tx} }

func (s ErasureAccess) HideForErasure(ctx context.Context, id value.ID, at time.Time) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.cases SET deletion_requested_at=coalesce(deletion_requested_at,$2),
		visibility='hidden',moderation_state='hidden',version=least(version+1,9007199254740991),updated_at=$2
		WHERE id=$1`, pgtype.UUID(id), pgtype.Timestamptz{Time: at, Valid: true})
	return err
}
