package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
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
