package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ModerationWrites struct{ tx pgx.Tx }

func BindModeration(tx pgx.Tx) ModerationWrites { return ModerationWrites{tx: tx} }

func (s ModerationWrites) ApplyDecision(ctx context.Context, p contract.ModerationDecision) (contract.ModerationResult, error) {
	row := s.tx.QueryRow(ctx, `UPDATE public.case_media SET moderation_state=$2,sensitivity=$3 WHERE id=$1
			RETURNING processing_state,moderation_state,sensitivity`, pgtype.UUID(p.MediaID), p.Moderation, p.Sensitivity)
	var out contract.ModerationResult
	err := row.Scan(&out.Processing, &out.Moderation, &out.Sensitivity)
	return out, dbtx.Result(err)
}
