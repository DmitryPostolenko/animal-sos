package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type StaffGrantTargets struct{ tx pgx.Tx }

func BindStaffGrantTargets(tx pgx.Tx) StaffGrantTargets { return StaffGrantTargets{tx: tx} }

func (s StaffGrantTargets) MediaTarget(ctx context.Context, p contract.StaffGrantTargetParams) (contract.StaffGrantTargetResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT c.region_id,
			CASE WHEN $2::text='original' THEN m.source_key ELSE m.processed_key END,
			CASE WHEN $2::text='original' THEN u.content_type ELSE 'image/jpeg' END,
			CASE WHEN $2::text='original' THEN u.byte_size ELSE 2097152::bigint END,
			least(clock_timestamp()+interval '60 seconds', $5::timestamptz,
				coalesce(c.closed_at+interval '90 days','infinity'::timestamptz),
				CASE WHEN $2::text='original' THEN raw.delete_after ELSE 'infinity'::timestamptz END)
		FROM public.case_media m
		JOIN public.cases c ON c.id=m.case_id
		JOIN public.media_upload_sessions u ON u.id=m.upload_id AND u.attached_id=m.id
		LEFT JOIN public.media_object_cleanup raw ON raw.object_key=m.source_key
		WHERE m.id=$1 AND ($3::boolean OR c.region_id=ANY($4::uuid[]))
			AND m.processing_state='ready' AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')
			AND c.visibility<>'hidden' AND m.moderation_state<>'blocked' AND m.sensitivity<>'prohibited'
			AND ($2::text='processed' OR raw.delete_after>clock_timestamp())
		FOR SHARE OF c,m,u`, pgtype.UUID(p.ID), p.Rendition, p.GlobalScope, dbtx.UUIDs(p.Regions), p.ExpiresAt)
	var out contract.StaffGrantTargetResult
	err := row.Scan((*pgtype.UUID)(&out.RegionID), &out.ObjectKey, &out.ContentType, &out.ByteLimit, &out.ExpiresAt)
	return out, dbtx.Result(err)
}
