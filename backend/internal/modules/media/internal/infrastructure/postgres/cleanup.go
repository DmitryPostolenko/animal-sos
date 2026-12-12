package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Jobs) ClaimCleanup(ctx context.Context, token value.ID) (string, bool, error) {
	var key string
	err := s.Pool.QueryRow(ctx, `WITH due AS (SELECT object_key FROM public.media_object_cleanup
        WHERE greatest(delete_after,write_until)<=clock_timestamp() ORDER BY greatest(delete_after,write_until),object_key
        LIMIT 1 FOR UPDATE SKIP LOCKED)
        UPDATE public.media_object_cleanup o SET delete_after=clock_timestamp()+interval '1 minute',cleanup_token=$1
        FROM due WHERE o.object_key=due.object_key RETURNING o.object_key`, pgtype.UUID(token)).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return key, err == nil, err
}

func (s Jobs) Release(ctx context.Context, key string, token value.ID) error {
	_, err := s.Pool.Exec(ctx, `WITH removed AS (
        DELETE FROM public.media_object_cleanup WHERE object_key=$1 AND cleanup_token=$2
        AND (sweep_until IS NULL OR sweep_until<=clock_timestamp()) RETURNING object_key)
        UPDATE public.media_object_cleanup SET delete_after=least(sweep_until,clock_timestamp()+interval '1 hour'),cleanup_token=NULL
        WHERE object_key=$1 AND cleanup_token=$2 AND sweep_until>clock_timestamp()`, key, pgtype.UUID(token))
	return err
}

func (s Jobs) Grants(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM public.mobile_media_grants WHERE expires_at<=clock_timestamp()`)
	return err
}

func (s Jobs) StaffGrants(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM public.staff_media_grants WHERE expires_at<=clock_timestamp()`)
	return err
}

func (s Jobs) Keys(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM public.media_completion_keys WHERE expires_at<=clock_timestamp()`)
	return err
}

func (s Jobs) Uploads(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM public.media_upload_sessions WHERE attached_id IS NULL AND
        created_at<=clock_timestamp()-interval '24 hours'`)
	return err
}

func (s Jobs) Media(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM public.case_media m USING public.cases c WHERE m.case_id=c.id
        AND c.closed_at<=clock_timestamp()-interval '90 days'`)
	return err
}
