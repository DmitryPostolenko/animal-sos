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
