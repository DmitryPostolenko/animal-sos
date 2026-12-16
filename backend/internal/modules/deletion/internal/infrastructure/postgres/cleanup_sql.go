package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasurebatch"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func runErasure(ctx context.Context, tx pgx.Tx, id pgtype.UUID, statements ...string) error {
	var batch pgx.Batch
	for _, sql := range statements {
		batch.Queue(sql, id)
	}
	return tx.SendBatch(ctx, &batch).Close()
}

// Reports may still require a moderation decision. Preserve the decision,
// category and IDs, and erase the associated free text across review stages.
func redactReports(ctx context.Context, tx pgx.Tx, account, id pgtype.UUID) error {
	_, err := tx.Exec(ctx, `WITH affected AS MATERIALIZED (
		SELECT id FROM public.reports WHERE case_id=$2 OR reporter_id=$1 OR (target_type='user' AND target_id=$1)
		OR (target_type='message' AND target_id IN (SELECT id FROM public.case_messages WHERE sender_id=$1))
		FOR UPDATE
	), decisions AS (
		UPDATE public.report_decisions SET reason='redacted' WHERE actor_id=$1 OR report_id IN (SELECT id FROM affected)
	), appeals AS (
		UPDATE public.report_appeals a SET
			explanation=CASE WHEN report_id IN (SELECT id FROM affected) THEN 'redacted' ELSE explanation END,
			reason=CASE WHEN reason IS NOT NULL THEN 'redacted' END
		WHERE actor_id=$1 OR report_id IN (SELECT id FROM affected)
	), audits AS (
		UPDATE public.staff_audit_events SET reason=NULL WHERE target_type='report' AND target_id IN (SELECT id FROM affected)
	)
	UPDATE public.reports SET explanation=NULL WHERE id IN (SELECT id FROM affected)`, account, id)
	return err
}

func eraseCase(ctx context.Context, tx pgx.Tx, id pgtype.UUID, observation erasurebatch.CaseObservationDeletion, outbox erasurebatch.CaseOutboxDeletion) error {
	outboxSQL, err := outbox.CaseOutboxSQL()
	if err != nil {
		return err
	}
	observationSQL, err := observation.CaseObservationSQL()
	if err != nil {
		return err
	}
	if err := redactReports(ctx, tx, pgtype.UUID{}, id); err != nil {
		return err
	}
	return runErasure(ctx, tx, id,
		`UPDATE public.staff_audit_events SET reason=NULL WHERE
		(target_type='case' AND target_id=$1)
		OR (target_type='message' AND target_id IN (SELECT id FROM public.case_messages WHERE case_id=$1))
		OR (target_type='media' AND target_id IN (SELECT id FROM public.case_media WHERE case_id=$1))
		OR (target_type='operator_task' AND target_id IN (SELECT id FROM public.operator_tasks WHERE case_id=$1))
		OR (target_type='job' AND target_id IN (SELECT j.id FROM public.outbox_jobs j
			JOIN public.case_events e ON e.id=j.event_id WHERE e.case_id=$1))`,
		outboxSQL,
		`DELETE FROM public.in_app_notifications WHERE case_id=$1`,
		observationSQL,
		`DELETE FROM public.case_follows WHERE case_id=$1`,
		`DELETE FROM public.case_transition_requests WHERE case_id=$1`,
		`DELETE FROM public.case_review_requests WHERE case_id=$1`,
		`DELETE FROM public.idempotency_records WHERE case_id=$1`,
		`DELETE FROM public.case_observations WHERE case_id=$1`,
		`DELETE FROM public.case_messages WHERE case_id=$1`,
		`DELETE FROM public.case_private_details WHERE case_id=$1`,
		`DELETE FROM public.case_locations WHERE case_id=$1`,
		`UPDATE public.media_object_cleanup SET delete_after=least(delete_after,clock_timestamp()) WHERE case_id=$1`,
		`DELETE FROM public.media_upload_sessions WHERE case_id=$1`,
		`UPDATE public.case_assignments SET responder_id=NULL,end_reason='redacted' WHERE case_id=$1 AND ended_at IS NOT NULL`,
		`UPDATE public.case_events SET private_note=NULL,safe_payload='{}',actor_id=NULL WHERE case_id=$1`,
		`UPDATE public.cases SET outcome_note=NULL,private_data_erased_at=coalesce(private_data_erased_at,clock_timestamp()),
			create_digest=decode(repeat('00',32),'hex'),related_case_id=NULL,
			chat_moderation_revision=chat_moderation_revision+1 WHERE id=$1`)
}

func eraseAccount(ctx context.Context, tx pgx.Tx, id pgtype.UUID, outbox erasurebatch.SenderOutboxDeletion) error {
	senderOutboxSQL, err := outbox.SenderOutboxSQL()
	if err != nil {
		return err
	}
	if err := redactReports(ctx, tx, id, pgtype.UUID{}); err != nil {
		return err
	}
	return runErasure(ctx, tx, id,
		`UPDATE public.staff_audit_events SET reason=NULL WHERE actor_id=$1 OR
			(target_type IN ('user','responder') AND target_id=$1)
			OR (target_type='message' AND target_id IN (SELECT id FROM public.case_messages WHERE sender_id=$1))
			OR (target_type='staff_session' AND target_id IN (SELECT id FROM public.staff_sessions WHERE account_id=$1))
			OR (target_type='staff_grant' AND target_id IN (SELECT id FROM public.staff_grants WHERE account_id=$1))`,
		`DELETE FROM public.in_app_notifications WHERE recipient_id=$1 OR event_id IN
			(SELECT event_id FROM public.case_messages WHERE sender_id=$1)`,
		senderOutboxSQL,
		`UPDATE public.cases SET chat_moderation_revision=chat_moderation_revision+1 WHERE id IN
			(SELECT case_id FROM public.case_messages WHERE sender_id=$1)`,
		`UPDATE public.cases SET outcome_note=NULL WHERE closing_event_id IN (SELECT id FROM public.case_events WHERE actor_id=$1)`,
		`UPDATE public.case_assignments SET end_reason='redacted' WHERE ended_at IS NOT NULL AND
			(responder_id=$1 OR id IN (SELECT assignment_id FROM public.case_events WHERE actor_id=$1
				AND type IN ('assignment_released','completed','cancelled')))`,
		`UPDATE public.case_assignments SET responder_id=NULL WHERE responder_id=$1 AND ended_at IS NOT NULL`,
		`DELETE FROM public.case_messages WHERE sender_id=$1`,
		`DELETE FROM public.case_observations WHERE author_id=$1`,
		`UPDATE public.case_events SET actor_id=NULL,safe_payload='{}',private_note=NULL WHERE actor_id=$1`,
		`DELETE FROM public.case_review_requests WHERE reporter_id=$1`,
		`DELETE FROM public.case_transition_requests WHERE account_id=$1`,
		`DELETE FROM public.idempotency_records WHERE account_id=$1`,
		`DELETE FROM public.case_follows WHERE user_id=$1`,
		`DELETE FROM public.user_blocks WHERE blocker_id=$1 OR blocked_user_id=$1`,
		`DELETE FROM public.user_block_requests WHERE actor_id=$1`,
		`DELETE FROM public.moderation_notices WHERE recipient_id=$1`,
		`DELETE FROM public.report_requests WHERE actor_id=$1`,
		`DELETE FROM public.responder_profiles WHERE user_id=$1`,
		`UPDATE public.responder_reviews SET reviewer_id=NULL,reason='redacted' WHERE reviewer_id=$1`,
		`DELETE FROM public.responder_request_keys WHERE account_id=$1`,
		`DELETE FROM public.geocoding_limits WHERE account_id=$1`,
		`DELETE FROM public.media_upload_sessions WHERE owner_id=$1`,
		`DELETE FROM public.identity_rate_events WHERE scope_key IN (SELECT c.email_key FROM public.identity_challenges c
			JOIN public.identity_accounts a ON c.email=a.email WHERE a.id=$1)`,
		`DELETE FROM public.identity_challenges WHERE deletion_account_id=$1 OR email=(SELECT email FROM public.identity_accounts WHERE id=$1)`,
		`DELETE FROM public.identity_document_acceptances WHERE account_id=$1`,
		`DELETE FROM public.identity_families WHERE account_id=$1`,
		`DELETE FROM public.staff_sessions WHERE account_id=$1`,
		`DELETE FROM public.staff_grants WHERE account_id=$1`,
		`DELETE FROM public.staff_role_requests WHERE actor_id=$1`,
		`DELETE FROM public.staff_directory_requests WHERE actor_id=$1`,
		`DELETE FROM public.staff_factors WHERE account_id=$1`,
		`DELETE FROM public.staff_pending WHERE account_id=$1`,
		`UPDATE public.identity_accounts SET status='deleted',email='deleted:'||id::text,display_name=NULL,
			locale='und',usage_intent=NULL,responder_verified=false,suspension_region_id=NULL WHERE id=$1`)
}

func lockCleanupJob(ctx context.Context, tx pgx.Tx) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,account_id,case_id,data_erased_at IS NOT NULL
			FROM public.deletion_jobs WHERE status IN ('requested','processing','failed')
			AND available_at<=clock_timestamp() ORDER BY available_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`)
}

func setCleanupTimeouts(ctx context.Context, tx pgx.Tx) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "SET LOCAL lock_timeout = '2s'; SET LOCAL statement_timeout = '5s'")
}

func failCleanup(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.deletion_jobs SET status='failed',attempts=least(attempts,2147483646)+1,
			available_at=clock_timestamp()+make_interval(secs=>least(3600,5*(1<<least(attempts,10))))
			WHERE id=$1`, id)
}

func startCleanup(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.deletion_jobs SET status='processing',available_at=clock_timestamp()
				WHERE id=$1`, id)
}

func expediteObjectCleanup(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.media_object_cleanup c SET delete_after=least(c.delete_after,clock_timestamp())
			FROM public.deletion_job_objects o WHERE o.job_id=$1 AND o.object_key=c.object_key`, id)
}

func objectsPending(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.media_object_cleanup c
		JOIN public.deletion_job_objects o USING(object_key) WHERE o.job_id=$1)
		OR EXISTS (SELECT 1 FROM public.media_object_cleanup WHERE owner_id IS NULL AND case_id IS NULL
		AND isfinite(delete_after) AND split_part(object_key,'/',1) IN ('accepted','processed','preview','quarantine'))`, id)
}

func awaitObjects(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.deletion_jobs SET status='processing',
			data_erased_at=coalesce(data_erased_at,clock_timestamp()),available_at=clock_timestamp()+interval '10 seconds'
			WHERE id=$1`, id)
}

func clearJobObjects(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `DELETE FROM public.deletion_job_objects WHERE job_id=$1`, id)
}

func completeCleanup(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.deletion_jobs SET status='completed',data_erased_at=coalesce(data_erased_at,clock_timestamp()),
		completed_at=clock_timestamp() WHERE id=$1`, id)
}

func lockCase(ctx context.Context, tx pgx.Tx, caseID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT deletion_requested_at IS NOT NULL FROM public.cases WHERE id=$1 FOR UPDATE`, caseID)
}

func lockAccount(ctx context.Context, tx pgx.Tx, account pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT status IN ('deletion_pending','deleted') FROM public.identity_accounts WHERE id=$1 FOR UPDATE`, account)
}

func nextAccountCase(ctx context.Context, tx pgx.Tx, account pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,deletion_requested_at IS NOT NULL FROM public.cases
		WHERE author_id=$1 AND private_data_erased_at IS NULL ORDER BY id LIMIT 1 FOR UPDATE`, account)
}

func pruneAudit(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, `DELETE FROM public.staff_audit_events WHERE id IN
		(SELECT id FROM public.staff_audit_events WHERE created_at<=clock_timestamp()-interval '180 days'
		ORDER BY created_at,id LIMIT 256 FOR UPDATE SKIP LOCKED)`)
}

func nextRetentionCase(ctx context.Context, tx pgx.Tx) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id FROM public.cases WHERE closed_at<=clock_timestamp()-interval '90 days'
				AND private_data_erased_at IS NULL ORDER BY closed_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`)
}
