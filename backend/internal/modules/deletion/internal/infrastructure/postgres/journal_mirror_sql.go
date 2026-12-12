package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func pendingEntries(ctx context.Context, tx pgx.Tx, batchSize int) (pgx.Rows, error) {
	return tx.Query(ctx, `SELECT id,kind,target_id,job_id,recorded_at FROM public.privacy_journal_entries
			WHERE mirrored_at IS NULL ORDER BY recorded_at,id LIMIT $1 FOR UPDATE SKIP LOCKED`, batchSize)
}

func markMirrored(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "UPDATE public.privacy_journal_entries SET mirrored_at=clock_timestamp() WHERE id=$1", id)
}
