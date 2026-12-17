package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ModerationTargets struct{ tx pgx.Tx }

func BindModeration(tx pgx.Tx) ModerationTargets { return ModerationTargets{tx: tx} }

func (s ModerationTargets) ApplyDecision(ctx context.Context, p contract.ModerationDecision) (contract.ModerationResult, error) {
	row := s.tx.QueryRow(ctx, `UPDATE public.case_media SET moderation_state=$2,sensitivity=$3 WHERE id=$1
			RETURNING processing_state,moderation_state,sensitivity`, pgtype.UUID(p.MediaID), p.Moderation, p.Sensitivity)
	var out contract.ModerationResult
	err := row.Scan(&out.Processing, &out.Moderation, &out.Sensitivity)
	return out, dbtx.Result(err)
}

func (s ModerationTargets) LockReviewMedia(ctx context.Context, id value.ID, caseID value.ID) (contract.LockedReviewMedia, error) {
	row := s.tx.QueryRow(ctx, `SELECT id,processing_state,moderation_state,sensitivity FROM public.case_media
			WHERE id=$1 AND case_id=$2 AND processing_state<>'deleted' FOR UPDATE`, pgtype.UUID(id), pgtype.UUID(caseID))
	var out contract.LockedReviewMedia
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.Processing, &out.Moderation, &out.Sensitivity)
	return out, dbtx.Result(err)
}
