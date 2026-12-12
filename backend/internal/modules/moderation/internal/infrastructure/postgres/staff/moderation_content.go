package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) MediaReviewPage(ctx context.Context, p contract.StaffMediaReviewPageParams) ([]contract.StaffMediaReviewItem, error) {
	rows, err := s.tx.Query(ctx, `SELECT m.id,m.processing_state,m.moderation_state,m.sensitivity,m.case_id,c.region_id,u.created_at
		FROM public.case_media m JOIN public.cases c ON c.id=m.case_id
		JOIN public.media_upload_sessions u ON u.id=m.upload_id
		WHERE ($1::boolean OR c.region_id=ANY($2::uuid[]))
			AND ($3::uuid IS NULL OR c.region_id=$3) AND ($4='' OR m.moderation_state=$4)
			AND m.processing_state<>'deleted' AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')
			AND ($5::uuid IS NULL OR m.id>$5) ORDER BY m.id LIMIT $6`, p.GlobalScope, dbtx.UUIDs(p.Regions), pgtype.UUID(p.RegionID), p.State, pgtype.UUID(p.After), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]contract.StaffMediaReviewItem{}, rows, func(row pgx.CollectableRow) (contract.StaffMediaReviewItem, error) {
		var out contract.StaffMediaReviewItem
		err := row.Scan((*pgtype.UUID)(&out.ID), &out.Processing, &out.Moderation, &out.Sensitivity, (*pgtype.UUID)(&out.CaseID), (*pgtype.UUID)(&out.RegionID), &out.CreatedAt)
		return out, err
	})
}

func (s Store) LockReviewMedia(ctx context.Context, id value.ID, caseID value.ID) (contract.StaffLockReviewMediaResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT id,processing_state,moderation_state,sensitivity FROM public.case_media
			WHERE id=$1 AND case_id=$2 AND processing_state<>'deleted' FOR UPDATE`, pgtype.UUID(id), pgtype.UUID(caseID))
	var out contract.StaffLockReviewMediaResult
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.Processing, &out.Moderation, &out.Sensitivity)
	return out, dbtx.Result(err)
}

func (s Store) ApplyMediaDecision(ctx context.Context, id value.ID, moderation string, sensitivity string) (contract.StaffApplyMediaDecisionResult, error) {
	row := s.tx.QueryRow(ctx, `UPDATE public.case_media SET moderation_state=$2,sensitivity=$3 WHERE id=$1
			RETURNING processing_state,moderation_state,sensitivity`, pgtype.UUID(id), moderation, sensitivity)
	var out contract.StaffApplyMediaDecisionResult
	err := row.Scan(&out.Processing, &out.Moderation, &out.Sensitivity)
	return out, dbtx.Result(err)
}

func (s Store) LockMessage(ctx context.Context, id value.ID, caseID value.ID) (contract.StaffLockMessageResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT id,event_id,moderation_state,coalesce(moderated_at,sent_at)
			FROM public.case_messages WHERE id=$1 AND case_id=$2 FOR UPDATE`, pgtype.UUID(id), pgtype.UUID(caseID))
	var out contract.StaffLockMessageResult
	err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.EventID), &out.State, &out.UpdatedAt)
	return out, dbtx.Result(err)
}

func (s Store) ModerateMessage(ctx context.Context, id value.ID, next string) (contract.StaffModerateMessageResult, error) {
	row := s.tx.QueryRow(ctx, `UPDATE public.case_messages SET moderation_state=$2,moderated_at=clock_timestamp()
			WHERE id=$1 RETURNING moderation_state,moderated_at`, pgtype.UUID(id), next)
	var out contract.StaffModerateMessageResult
	err := row.Scan(&out.State, &out.UpdatedAt)
	return out, dbtx.Result(err)
}

func (s Store) ContentCase(ctx context.Context, id value.ID, kind string) (value.ID, error) {
	query := `SELECT m.case_id FROM public.case_messages m JOIN public.cases c ON c.id=m.case_id
		WHERE m.id=$1 AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')`
	if kind == "media" {
		query = `SELECT m.case_id FROM public.case_media m JOIN public.cases c ON c.id=m.case_id
			WHERE m.id=$1 AND m.processing_state<>'deleted'
			AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')`
	}
	row := s.tx.QueryRow(ctx, query, pgtype.UUID(id))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) CancelMessageJobs(ctx context.Context, eventID value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.outbox_jobs
		SET status='superseded',lease_until=NULL,lease_token=NULL,last_error_code='GRANT_OR_EVENT_STALE'
		WHERE event_id=$1 AND kind='case_message' AND status IN ('pending','leased','failed')`, pgtype.UUID(eventID))
	return err
}

func (s Store) RemoveMessageNotifications(ctx context.Context, eventID value.ID) error {
	_, err := s.tx.Exec(ctx, "DELETE FROM public.in_app_notifications WHERE event_id=$1 AND type='case_message_received'", pgtype.UUID(eventID))
	return err
}
