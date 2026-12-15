package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ModerationWrites struct{ tx pgx.Tx }

func BindModeration(tx pgx.Tx) ModerationWrites { return ModerationWrites{tx: tx} }

func (s ModerationWrites) ApplyMessageDecision(ctx context.Context, id value.ID, next string) (contract.ModerationResult, error) {
	row := s.tx.QueryRow(ctx, `UPDATE public.case_messages SET moderation_state=$2,moderated_at=clock_timestamp()
			WHERE id=$1 RETURNING moderation_state,moderated_at`, pgtype.UUID(id), next)
	var out contract.ModerationResult
	err := row.Scan(&out.State, &out.UpdatedAt)
	return out, dbtx.Result(err)
}
