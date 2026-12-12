package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func createReplayTable(ctx context.Context, tx pgx.Tx) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `CREATE TEMP TABLE recovery_records (
		id uuid PRIMARY KEY, kind text NOT NULL, target_id uuid NOT NULL, job_id uuid UNIQUE,
		recorded_at timestamptz NOT NULL, UNIQUE (kind,target_id)) ON COMMIT DROP`)
}

func checkReplay(ctx context.Context, tx pgx.Tx) pgx.Row {
	return tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM public.privacy_journal_entries p LEFT JOIN pg_temp.recovery_records r USING (id)
		WHERE (r.id IS NULL AND p.mirrored_at IS NOT NULL)
			OR (r.id IS NOT NULL AND (r.kind,r.target_id,r.job_id,r.recorded_at)
				IS DISTINCT FROM (p.kind,p.target_id,p.job_id,p.recorded_at))
	) OR EXISTS (
		SELECT FROM public.deletion_jobs j LEFT JOIN pg_temp.recovery_records r ON r.job_id=j.id
		LEFT JOIN public.identity_accounts a ON a.id=j.account_id
		LEFT JOIN public.cases c ON c.id=j.case_id
		WHERE r.id IS NULL OR j.requested_at<>r.recorded_at
			OR CASE r.kind WHEN 'delete_account' THEN j.account_id ELSE j.case_id END IS DISTINCT FROM r.target_id
			OR (j.account_id IS NOT NULL AND a.status NOT IN ('deletion_pending','deleted'))
			OR (j.case_id IS NOT NULL AND (c.deletion_requested_at IS NULL OR c.visibility<>'hidden'))
	)`)
}

func saveReplay(ctx context.Context, tx pgx.Tx) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.privacy_journal_entries AS p
		(id,kind,target_id,job_id,recorded_at,mirrored_at)
		SELECT id,kind,target_id,job_id,recorded_at,clock_timestamp() FROM pg_temp.recovery_records
		ON CONFLICT (id) DO UPDATE SET mirrored_at=excluded.mirrored_at WHERE p.mirrored_at IS NULL`)
}

func replaySessions(ctx context.Context, tx pgx.Tx, target pgtype.UUID, at time.Time) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.staff_sessions SET revoked_at=$2,step_up_until=NULL
			WHERE id=$1 AND revoked_at IS NULL`, target, at)
}

func replayGrants(ctx context.Context, tx pgx.Tx, target pgtype.UUID, at time.Time) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `WITH revoked AS (
			UPDATE public.staff_grants SET revoked_at=$2 WHERE id=$1 AND revoked_at IS NULL RETURNING account_id
		), revoked_sessions AS (
			UPDATE public.staff_sessions SET revoked_at=$2,step_up_until=NULL
			WHERE account_id IN (SELECT account_id FROM revoked) AND revoked_at IS NULL
		)
		DELETE FROM public.staff_pending WHERE account_id IN (SELECT account_id FROM revoked)`, target, at)
}

func replayDevices(ctx context.Context, tx pgx.Tx, target pgtype.UUID, at time.Time) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.push_devices
			SET disabled_at=$2,updated_at=$2,token_cipher=NULL,token_digest=NULL,revision=revision+1
			WHERE id=$1 AND disabled_at IS NULL`, target, at)
}

func replayContacts(ctx context.Context, tx pgx.Tx, target pgtype.UUID, at time.Time) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.regional_contacts
			SET removed_at=$2,name=NULL,organization_name=NULL,phone=NULL,url=NULL,
				capabilities='{}'::text[],hours='[]'::jsonb
			WHERE id=$1 AND removed_at IS NULL`, target, at)
}

func targetExists(ctx context.Context, tx pgx.Tx, target pgtype.UUID, kind string) pgx.Row {
	query := "SELECT EXISTS (SELECT FROM public.cases WHERE id=$1)"
	if kind == "delete_account" {
		query = "SELECT EXISTS (SELECT FROM public.identity_accounts WHERE id=$1)"
	}
	return tx.QueryRow(ctx, query, target)
}
