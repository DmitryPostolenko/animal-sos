package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ModerationTargets struct{ tx pgx.Tx }

func BindModeration(tx pgx.Tx) ModerationTargets { return ModerationTargets{tx: tx} }

func (s ModerationTargets) ApplyMessageDecision(ctx context.Context, id value.ID, next string) (contract.ModerationResult, error) {
	row := s.tx.QueryRow(ctx, `UPDATE public.case_messages SET moderation_state=$2,moderated_at=clock_timestamp()
			WHERE id=$1 RETURNING moderation_state,moderated_at`, pgtype.UUID(id), next)
	var out contract.ModerationResult
	err := row.Scan(&out.State, &out.UpdatedAt)
	return out, dbtx.Result(err)
}

func (s ModerationTargets) LockMessage(ctx context.Context, id value.ID, caseID value.ID) (contract.LockedMessage, error) {
	row := s.tx.QueryRow(ctx, `SELECT id,event_id,moderation_state,coalesce(moderated_at,sent_at)
			FROM public.case_messages WHERE id=$1 AND case_id=$2 FOR UPDATE`, pgtype.UUID(id), pgtype.UUID(caseID))
	var out contract.LockedMessage
	err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.EventID), &out.State, &out.UpdatedAt)
	return out, dbtx.Result(err)
}
