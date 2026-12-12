package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type MediaReviewPageParams struct {
	GlobalScope bool
	Regions     []pgtype.UUID
	RegionID    pgtype.UUID
	State       string
	After       pgtype.UUID
	Limit       int
}

func MediaReviewPage(ctx context.Context, tx pgx.Tx, p MediaReviewPageParams) (pgx.Rows, error) {
	return tx.Query(ctx, `SELECT m.id,m.processing_state,m.moderation_state,m.sensitivity,m.case_id,c.region_id,u.created_at
		FROM public.case_media m JOIN public.cases c ON c.id=m.case_id
		JOIN public.media_upload_sessions u ON u.id=m.upload_id
		WHERE ($1::boolean OR c.region_id=ANY($2::uuid[]))
			AND ($3::uuid IS NULL OR c.region_id=$3) AND ($4='' OR m.moderation_state=$4)
			AND m.processing_state<>'deleted' AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')
			AND ($5::uuid IS NULL OR m.id>$5) ORDER BY m.id LIMIT $6`, p.GlobalScope, p.Regions, p.RegionID, p.State, p.After, p.Limit)
}

func LockReviewMedia(ctx context.Context, tx pgx.Tx, id pgtype.UUID, recordId pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,processing_state,moderation_state,sensitivity FROM public.case_media
			WHERE id=$1 AND case_id=$2 AND processing_state<>'deleted' FOR UPDATE`, id, recordId)
}

func ApplyMediaDecision(ctx context.Context, tx pgx.Tx, id pgtype.UUID, moderation string, sensitivity string) pgx.Row {
	return tx.QueryRow(ctx, `UPDATE public.case_media SET moderation_state=$2,sensitivity=$3 WHERE id=$1
			RETURNING processing_state,moderation_state,sensitivity`, id, moderation, sensitivity)
}

func LockMessage(ctx context.Context, tx pgx.Tx, id pgtype.UUID, recordId pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,event_id,moderation_state,coalesce(moderated_at,sent_at)
			FROM public.case_messages WHERE id=$1 AND case_id=$2 FOR UPDATE`, id, recordId)
}

func ModerateMessage(ctx context.Context, tx pgx.Tx, id pgtype.UUID, next string) pgx.Row {
	return tx.QueryRow(ctx, `UPDATE public.case_messages SET moderation_state=$2,moderated_at=clock_timestamp()
			WHERE id=$1 RETURNING moderation_state,moderated_at`, id, next)
}

func ContentCase(ctx context.Context, tx pgx.Tx, id pgtype.UUID, kind string) pgx.Row {
	query := `SELECT m.case_id FROM public.case_messages m JOIN public.cases c ON c.id=m.case_id
		WHERE m.id=$1 AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')`
	if kind == "media" {
		query = `SELECT m.case_id FROM public.case_media m JOIN public.cases c ON c.id=m.case_id
			WHERE m.id=$1 AND m.processing_state<>'deleted'
			AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')`
	}
	return tx.QueryRow(ctx, query, id)
}

func CancelMessageJobs(ctx context.Context, tx pgx.Tx, eventID pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.outbox_jobs
		SET status='superseded',lease_until=NULL,lease_token=NULL,last_error_code='GRANT_OR_EVENT_STALE'
		WHERE event_id=$1 AND kind='case_message' AND status IN ('pending','leased','failed')`, eventID)
}

func RemoveMessageNotifications(ctx context.Context, tx pgx.Tx, eventID pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "DELETE FROM public.in_app_notifications WHERE event_id=$1 AND type='case_message_received'", eventID)
}
