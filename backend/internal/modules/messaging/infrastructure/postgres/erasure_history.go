package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ErasureHistory struct{ tx pgx.Tx }

func BindErasureHistory(tx pgx.Tx) ErasureHistory { return ErasureHistory{tx: tx} }

func (s ErasureHistory) AdvanceHistoryRevision(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, "UPDATE public.cases SET chat_moderation_revision=chat_moderation_revision+1 WHERE id=$1", pgtype.UUID(id))
	return err
}
