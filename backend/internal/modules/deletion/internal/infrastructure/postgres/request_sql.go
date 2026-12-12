package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func lockAccountForDeletion(ctx context.Context, tx pgx.Tx, account pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT status FROM public.identity_accounts WHERE id=$1 FOR NO KEY UPDATE", account)
}

func ownedCases(ctx context.Context, tx pgx.Tx, account pgtype.UUID) (pgx.Rows, error) {
	return tx.Query(ctx, `SELECT c.id,c.region_id,c.author_id=$1 AND c.deletion_requested_at IS NULL,
        related.assigned,c.closed_at IS NULL,related.messages
		FROM public.cases c
		CROSS JOIN LATERAL (
		    SELECT EXISTS (SELECT 1 FROM public.case_assignments a WHERE a.case_id=c.id AND a.responder_id=$1 AND a.ended_at IS NULL) AS assigned,
		           EXISTS (SELECT 1 FROM public.case_messages m WHERE m.case_id=c.id AND m.sender_id=$1) AS messages
		) related
		WHERE (c.author_id=$1 AND c.deletion_requested_at IS NULL) OR related.assigned OR related.messages
		ORDER BY c.id FOR UPDATE OF c`, account)
}

func advanceModerationRevision(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "UPDATE public.cases SET chat_moderation_revision=chat_moderation_revision+1 WHERE id=$1", id)
}

func markAccount(ctx context.Context, tx pgx.Tx, account pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.identity_accounts SET status='deletion_pending',suspension_region_id=NULL WHERE id=$1`, account)
}

func clearInbox(ctx context.Context, tx pgx.Tx, account pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `DELETE FROM public.in_app_notifications WHERE recipient_id=$1`, account)
}

func revokeGrants(ctx context.Context, tx pgx.Tx, account pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.staff_grants SET revoked_at=clock_timestamp() WHERE account_id=$1 AND revoked_at IS NULL`, account)
}

func lockCaseForDeletion(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT region_id,closed_at IS NULL FROM public.cases WHERE id=$1 FOR UPDATE", id)
}

func receipt(ctx context.Context, tx pgx.Tx, accountID pgtype.UUID, caseID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,requested_at,cleanup_due_at FROM public.deletion_jobs WHERE account_id=$1 OR case_id=$2`, accountID, caseID)
}

func accountRegion(ctx context.Context, tx pgx.Tx, account pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT coalesce(p.region_id,a.suspension_region_id) FROM public.identity_accounts a
		LEFT JOIN public.responder_profiles p ON p.user_id=a.id WHERE a.id=$1`, account)
}

func requestTime(ctx context.Context, tx pgx.Tx) pgx.Row {
	return tx.QueryRow(ctx, "SELECT clock_timestamp()")
}

type CreateJobParams struct {
	ID           pgtype.UUID
	Account      pgtype.UUID
	CaseID       pgtype.UUID
	Region       pgtype.UUID
	RequestedAt  time.Time
	CleanupDueAt time.Time
}

func createJob(ctx context.Context, tx pgx.Tx, p CreateJobParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.deletion_jobs (id,account_id,case_id,region_id,requested_at,cleanup_due_at,available_at)
		VALUES ($1,$2,$3,$4,$5,$6,clock_timestamp())`, p.ID, p.Account, p.CaseID, p.Region, p.RequestedAt, p.CleanupDueAt)
}

func revokeCaseAccess(ctx context.Context, tx pgx.Tx, id pgtype.UUID, at pgtype.Timestamptz) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.cases SET deletion_requested_at=coalesce(deletion_requested_at,$2),
		visibility='hidden',moderation_state='hidden',version=least(version+1,9007199254740991),updated_at=$2
		WHERE id=$1`, id, at)
}

func closeTasks(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.operator_tasks (region_id,case_id,kind,dispatch_generation,due_at)
			SELECT region_id,id,'account_deletion_review',dispatch_generation,clock_timestamp()
			FROM public.cases WHERE id=$1 ON CONFLICT DO NOTHING`, id)
}

func hideMedia(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.case_media SET processing_state='deleted' WHERE case_id=$1 AND processing_state<>'deleted'`, id)
}

func clearCaseNotifications(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "DELETE FROM public.in_app_notifications WHERE case_id=$1", id)
}

func cancelDeliveries(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.outbox_jobs j SET status='superseded',lease_until=NULL,lease_token=NULL,last_error_code='GRANT_OR_EVENT_STALE'
		FROM public.case_events e WHERE e.id=j.event_id AND e.case_id=$1 AND j.status IN ('pending','leased','failed')`, id)
}

func trackObjects(ctx context.Context, tx pgx.Tx, job pgtype.UUID, account pgtype.UUID, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `WITH tracked AS (
        INSERT INTO public.deletion_job_objects (job_id,object_key)
		SELECT $1,object_key FROM (
            SELECT object_key FROM public.media_object_cleanup WHERE owner_id=$2 OR case_id=$3
            UNION
			SELECT upload.quarantine_key AS object_key FROM public.media_upload_sessions upload
			WHERE upload.owner_id=$2 OR upload.case_id=$3
			UNION
			SELECT key.object_key FROM public.case_media m
			CROSS JOIN LATERAL unnest(ARRAY[m.source_key,m.processed_key,m.preview_key,
				'processed/'||m.lease_token::text,'preview/'||m.lease_token::text]) key(object_key)
			WHERE (m.owner_id=$2 OR m.case_id=$3) AND key.object_key IS NOT NULL
		) objects ON CONFLICT DO NOTHING RETURNING object_key
        )
        UPDATE public.media_object_cleanup o SET delete_after=least(o.delete_after,clock_timestamp())
        FROM tracked WHERE o.object_key=tracked.object_key`, job, account, id)
}

type RecordJournalParams struct {
	ID     pgtype.UUID
	Kind   string
	Target pgtype.UUID
	Job    pgtype.UUID
	At     time.Time
}

func recordJournal(ctx context.Context, tx pgx.Tx, p RecordJournalParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.privacy_journal_entries (id,kind,target_id,job_id,recorded_at,mirrored_at)
		VALUES ($1,$2,$3,$4,$5,clock_timestamp()) ON CONFLICT (kind,target_id) DO NOTHING`, p.ID, p.Kind, p.Target, p.Job, p.At)
}
