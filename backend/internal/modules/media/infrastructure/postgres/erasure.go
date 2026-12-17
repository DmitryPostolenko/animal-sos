package postgres

import (
	"context"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Erasure struct{ tx pgx.Tx }

func BindErasure(tx pgx.Tx) Erasure { return Erasure{tx: tx} }

func (s Erasure) RetireCaseMedia(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.case_media SET processing_state='deleted' WHERE case_id=$1 AND processing_state<>'deleted'`, pgtype.UUID(id))
	return err
}
