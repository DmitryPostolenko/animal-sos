package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ClaimMedia(ctx context.Context, tx pgx.Tx) pgx.Row {
	return tx.QueryRow(ctx, `SELECT m.id,m.case_id,m.owner_id,m.upload_id,m.source_key,m.attempts,u.content_type,u.byte_size
        FROM public.case_media m JOIN public.media_upload_sessions u ON u.id=m.upload_id
        WHERE (m.processing_state='queued' AND m.available_at<=clock_timestamp())
           OR (m.processing_state='processing' AND m.lease_until<=clock_timestamp())
        ORDER BY m.available_at,m.id LIMIT 1 FOR UPDATE OF m SKIP LOCKED`)
}

func FailExhaustedJob(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.case_media SET processing_state='failed',lease_until=NULL,lease_token=NULL WHERE id=$1`, id)
}

func LeaseMedia(ctx context.Context, tx pgx.Tx, id pgtype.UUID, attempts int, token pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.case_media SET attempts=$2,lease_token=$3,lease_until=clock_timestamp()+interval '60 seconds',
        processing_state='processing' WHERE id=$1`, id, attempts, token)
}

func LockOwner(ctx context.Context, tx pgx.Tx, owner pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT status='active' FROM public.identity_accounts WHERE id=$1 FOR SHARE`, owner)
}

func LockCase(ctx context.Context, tx pgx.Tx, caseID pgtype.UUID, owner pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT author_id=$2 AND closed_at IS NULL AND visibility<>'hidden' FROM public.cases
        WHERE id=$1 FOR SHARE`, caseID, owner)
}

type LockMediaParams struct {
	ID       pgtype.UUID
	CaseID   pgtype.UUID
	Owner    pgtype.UUID
	UploadID pgtype.UUID
	Token    pgtype.UUID
}

func LockMedia(ctx context.Context, tx pgx.Tx, p LockMediaParams) pgx.Row {
	return tx.QueryRow(ctx, `SELECT m.moderation_state<>'blocked' AND u.attached_id=m.id FROM public.case_media m
        JOIN public.media_upload_sessions u ON u.id=m.upload_id WHERE m.id=$1 AND m.case_id=$2 AND m.owner_id=$3 AND u.id=$4
        AND m.processing_state='processing' AND m.lease_token=$5 AND m.lease_until>clock_timestamp() FOR UPDATE OF m,u`, p.ID, p.CaseID, p.Owner, p.UploadID, p.Token)
}

type CompleteMediaParams struct {
	ID           pgtype.UUID
	State        string
	Processed    *string
	Preview      *string
	RetrySeconds int
	Token        pgtype.UUID
}

func CompleteMedia(ctx context.Context, tx pgx.Tx, p CompleteMediaParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.case_media SET processing_state=$2,processed_key=$3,preview_key=$4,
        lease_token=NULL,lease_until=NULL,available_at=clock_timestamp()+make_interval(secs=>$5)
        WHERE id=$1 AND lease_token=$6 AND lease_until>clock_timestamp()`, p.ID, p.State, p.Processed, p.Preview, p.RetrySeconds, p.Token)
}

func ClaimCleanup(ctx context.Context, pool *pgxpool.Pool, token pgtype.UUID) pgx.Row {
	return pool.QueryRow(ctx, `WITH due AS (SELECT object_key FROM public.media_object_cleanup
        WHERE greatest(delete_after,write_until)<=clock_timestamp() ORDER BY greatest(delete_after,write_until),object_key
        LIMIT 1 FOR UPDATE SKIP LOCKED)
        UPDATE public.media_object_cleanup o SET delete_after=clock_timestamp()+interval '1 minute',cleanup_token=$1
        FROM due WHERE o.object_key=due.object_key RETURNING o.object_key`, token)
}

func ReleaseObject(ctx context.Context, pool *pgxpool.Pool, key string, token pgtype.UUID) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, `WITH removed AS (
        DELETE FROM public.media_object_cleanup WHERE object_key=$1 AND cleanup_token=$2
        AND (sweep_until IS NULL OR sweep_until<=clock_timestamp()) RETURNING object_key)
        UPDATE public.media_object_cleanup SET delete_after=least(sweep_until,clock_timestamp()+interval '1 hour'),cleanup_token=NULL
        WHERE object_key=$1 AND cleanup_token=$2 AND sweep_until>clock_timestamp()`, key, token)
}

func PruneGrants(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, `DELETE FROM public.mobile_media_grants WHERE expires_at<=clock_timestamp()`)
}

func PruneStaffGrants(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, `DELETE FROM public.staff_media_grants WHERE expires_at<=clock_timestamp()`)
}

func PruneKeys(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, `DELETE FROM public.media_completion_keys WHERE expires_at<=clock_timestamp()`)
}

func PruneUploads(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, `DELETE FROM public.media_upload_sessions WHERE attached_id IS NULL AND
        created_at<=clock_timestamp()-interval '24 hours'`)
}

func PruneMedia(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, `DELETE FROM public.case_media m USING public.cases c WHERE m.case_id=c.id
        AND c.closed_at<=clock_timestamp()-interval '90 days'`)
}
