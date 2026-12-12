package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) CountMediaGrants(ctx context.Context, id value.ID) (int, error) {
	row := s.tx.QueryRow(ctx, `SELECT count(*) FROM public.staff_media_grants
			WHERE staff_session_id=$1 AND expires_at>clock_timestamp()`, pgtype.UUID(id))
	var out int
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) InsertMediaGrant(ctx context.Context, p application.InsertMediaGrantParams) error {
	_, err := s.tx.Exec(ctx, `INSERT INTO public.staff_media_grants
			(token_digest,staff_session_id,media_id,rendition,reason,expires_at)
			VALUES($1,$2,$3,$4,$5,$6)`, p.GrantDigest, pgtype.UUID(p.ID), pgtype.UUID(p.MediaID), p.Rendition, p.Reason, p.ExpiresAt)
	return err
}

func (s Store) MediaTarget(ctx context.Context, p application.MediaTargetParams) (application.MediaTargetResult, error) {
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
	var out application.MediaTargetResult
	err := row.Scan((*pgtype.UUID)(&out.RegionID), &out.ObjectKey, &out.ContentType, &out.ByteLimit, &out.ExpiresAt)
	return out, dbtx.Result(err)
}

func (s Store) MediaGrant(ctx context.Context, digest []byte, id value.ID, mediaID value.ID) (application.MediaGrantResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT rendition,reason FROM public.staff_media_grants
			WHERE token_digest=$1 AND staff_session_id=$2 AND media_id=$3
			AND consumed_at IS NULL AND expires_at>clock_timestamp()`, digest, pgtype.UUID(id), pgtype.UUID(mediaID))
	var out application.MediaGrantResult
	err := row.Scan(&out.Rendition, &out.Reason)
	return out, dbtx.Result(err)
}

func (s Store) ConsumeGrant(ctx context.Context, digest []byte) error {
	_, err := s.tx.Exec(ctx, "UPDATE public.staff_media_grants SET consumed_at=clock_timestamp() WHERE token_digest=$1", digest)
	return err
}

func (s Store) VerifyGrant(ctx context.Context, digest []byte, id value.ID, mediaID value.ID) (bool, error) {
	row := s.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.staff_media_grants
			WHERE token_digest=$1 AND staff_session_id=$2 AND media_id=$3
			AND consumed_at IS NOT NULL AND expires_at>clock_timestamp())`, digest, pgtype.UUID(id), pgtype.UUID(mediaID))
	var out bool
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}
