package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func LockJournal(ctx context.Context, tx pgx.Tx) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "LOCK TABLE public.privacy_journal_entries IN SHARE MODE")
}

func JournalTime(ctx context.Context, tx pgx.Tx) pgx.Row {
	return tx.QueryRow(ctx, "SELECT clock_timestamp()")
}

func VerifyJobs(ctx context.Context, tx pgx.Tx) pgx.Row {
	return tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM public.deletion_jobs j
		LEFT JOIN public.privacy_journal_entries p ON p.job_id=j.id
			AND p.target_id=coalesce(j.account_id,j.case_id)
			AND p.kind=CASE WHEN j.account_id IS NOT NULL THEN 'delete_account' ELSE 'delete_case' END
			AND p.recorded_at=j.requested_at
		WHERE p.id IS NULL
	)`)
}

func VerifyEntries(ctx context.Context, tx pgx.Tx) (pgx.Rows, error) {
	return tx.Query(ctx, `SELECT id,kind,target_id,job_id,recorded_at,mirrored_at IS NOT NULL
		FROM public.privacy_journal_entries`)
}
