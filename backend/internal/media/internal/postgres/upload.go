package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func SetMediaTimeout(ctx context.Context, tx pgx.Tx) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "SET LOCAL lock_timeout='2000ms'")
}

func LockReporterCase(ctx context.Context, tx pgx.Tx, id pgtype.UUID, owner pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT closed_at IS NULL FROM public.cases WHERE id=$1 AND author_id=$2 AND visibility <> 'hidden'
        AND (closed_at IS NULL OR closed_at > clock_timestamp() - interval '90 days') FOR UPDATE`, id, owner)
}

func CheckQuota(ctx context.Context, tx pgx.Tx, caseID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(u.byte_size),0)::bigint FROM public.media_upload_sessions u
        LEFT JOIN public.case_media m ON m.upload_id=u.id WHERE u.case_id=$1 AND
        ((u.attached_id IS NULL AND u.expires_at>clock_timestamp()) OR m.processing_state <> 'deleted')`, caseID)
}

func CountRateEvents(ctx context.Context, tx pgx.Tx, scope []byte) pgx.Row {
	return tx.QueryRow(ctx, `SELECT count(*) FROM public.identity_rate_events WHERE scope_key=$1
        AND created_at>clock_timestamp()-interval '1 minute'`, scope)
}

func ReserveRate(ctx context.Context, tx pgx.Tx, scope []byte) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.identity_rate_events(scope_key,created_at) VALUES($1,clock_timestamp())`, scope)
}

func ReadUpload(ctx context.Context, tx pgx.Tx, owner pgtype.UUID, keyHash []byte) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,quarantine_key,expires_at,command_digest,expires_at>clock_timestamp()
            FROM public.media_upload_sessions WHERE owner_id=$1 AND create_key=$2`, owner, keyHash)
}

type InsertUploadParams struct {
	CaseID           pgtype.UUID
	Owner            pgtype.UUID
	KeyHash          []byte
	Digest           []byte
	ContentType      string
	ByteSize         int64
	Sensitivity      string
	SuspectedCruelty bool
	Raw              string
}

func InsertUpload(ctx context.Context, tx pgx.Tx, p InsertUploadParams) pgx.Row {
	return tx.QueryRow(ctx, `INSERT INTO public.media_upload_sessions
            (case_id,owner_id,create_key,command_digest,content_type,byte_size,sensitivity,suspected_cruelty,quarantine_key,expires_at)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,date_trunc('second',clock_timestamp())+interval '10 minutes')
            RETURNING id,expires_at`, p.CaseID, p.Owner, p.KeyHash, p.Digest, p.ContentType, p.ByteSize, p.Sensitivity, p.SuspectedCruelty, p.Raw)
}

func ScheduleCleanup(ctx context.Context, tx pgx.Tx, raw string, expires time.Time, owner pgtype.UUID, caseID pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.media_object_cleanup(object_key,delete_after,write_until,sweep_until,owner_id,case_id)
            VALUES($1,$2::timestamptz+interval '1 minute',$2,$2::timestamptz+interval '48 hours',$3,$4)`, raw, expires, owner, caseID)
}

type CreateMediaParams struct {
	ID          pgtype.UUID
	CaseID      pgtype.UUID
	Owner       pgtype.UUID
	Snapshot    string
	Sensitivity string
}

func CreateMedia(ctx context.Context, tx pgx.Tx, p CreateMediaParams) pgx.Row {
	return tx.QueryRow(ctx, `INSERT INTO public.case_media(upload_id,case_id,owner_id,source_key,sensitivity)
                VALUES($1,$2,$3,$4,$5) RETURNING id,processing_state,moderation_state,sensitivity`, p.ID, p.CaseID, p.Owner, p.Snapshot, p.Sensitivity)
}

func FinalizeUpload(ctx context.Context, tx pgx.Tx, id pgtype.UUID, bId pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.media_upload_sessions SET attached_id=$2 WHERE id=$1`, id, bId)
}

func LockUpload(ctx context.Context, tx pgx.Tx, id pgtype.UUID, owner pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT case_id FROM public.media_upload_sessions WHERE id=$1 AND owner_id=$2`, id, owner)
}

func ReadCompletion(ctx context.Context, tx pgx.Tx, id pgtype.UUID, caseID pgtype.UUID, owner pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT quarantine_key,content_type,byte_size,sensitivity,expires_at>clock_timestamp(),attached_id IS NOT NULL
        FROM public.media_upload_sessions WHERE id=$1 AND case_id=$2 AND owner_id=$3 FOR UPDATE`, id, caseID, owner)
}

func CompletedMedia(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,processing_state,moderation_state,sensitivity FROM public.case_media WHERE upload_id=$1 FOR UPDATE`, id)
}

func ReadCompletionKey(ctx context.Context, tx pgx.Tx, owner pgtype.UUID, k []byte, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.media_completion_keys WHERE owner_id=$1 AND key_digest=$2
        AND upload_id<>$3 AND expires_at>clock_timestamp())`, owner, k, id)
}

func ExistingKey(ctx context.Context, tx pgx.Tx, owner pgtype.UUID, key []byte, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.media_completion_keys WHERE owner_id=$1
        AND key_digest=$2 AND upload_id=$3 AND expires_at>clock_timestamp())`, owner, key, id)
}

func RecordCompletionKey(ctx context.Context, tx pgx.Tx, owner pgtype.UUID, key []byte, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.media_completion_keys(owner_id,key_digest,upload_id) VALUES($1,$2,$3)
        ON CONFLICT(owner_id,key_digest) DO UPDATE SET upload_id=excluded.upload_id,expires_at=excluded.expires_at
        WHERE media_completion_keys.expires_at<=clock_timestamp()`, owner, key, id)
}

func StageObject(ctx context.Context, tx pgx.Tx, key string, owner pgtype.UUID, caseID pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.media_object_cleanup(object_key,delete_after,write_until,owner_id,case_id)
        VALUES($1,clock_timestamp()+interval '5 minutes',clock_timestamp()+interval '5 minutes',$2,$3)`, key, owner, caseID)
}

func RetainObject(ctx context.Context, tx pgx.Tx, key string, lifetimeSeconds int) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.media_object_cleanup SET delete_after=coalesce(
        clock_timestamp()+make_interval(secs=>NULLIF($2::integer,0)), 'infinity'::timestamptz)
        WHERE object_key=$1 AND cleanup_token IS NULL AND write_until>clock_timestamp()`, key, lifetimeSeconds)
}
