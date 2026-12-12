package postgres

import (
	"context"
	"errors"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	tx   pgx.Tx
	auth identity.Access
}

func Work[T application.Session](pool *pgxpool.Pool, auth func(pgx.Tx) identity.Access, ports func(Store) T) application.Work[T] {
	return func(ctx context.Context, fn func(context.Context, T) error) error {
		err := unitofwork.Run(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='2000ms'"); err != nil {
				return err
			}
			return fn(ctx, ports(Store{tx: tx, auth: auth(tx)}))
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			return application.ErrBusy
		}
		return err
	}
}

func (s Store) Session(ctx context.Context, c identity.Credentials) (identity.Session, error) {
	return s.auth.Session(ctx, c)
}

func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ErrMissing
	}
	return err
}

func (s Store) Reporter(ctx context.Context, id, owner value.ID) (bool, error) {
	var active bool
	err := s.tx.QueryRow(ctx, `SELECT closed_at IS NULL FROM public.cases WHERE id=$1 AND author_id=$2 AND visibility <> 'hidden'
        AND (closed_at IS NULL OR closed_at > clock_timestamp() - interval '90 days') FOR UPDATE`, pgtype.UUID(id), pgtype.UUID(owner)).Scan(&active)
	return active, missing(err)
}

func (s Store) Count(ctx context.Context, scope []byte) (int, error) {
	var n int
	err := s.tx.QueryRow(ctx, `SELECT count(*) FROM public.identity_rate_events WHERE scope_key=$1
        AND created_at>clock_timestamp()-interval '1 minute'`, scope).Scan(&n)
	return n, err
}

func (s Store) Reserve(ctx context.Context, scope []byte) error {
	_, err := s.tx.Exec(ctx, `INSERT INTO public.identity_rate_events(scope_key,created_at) VALUES($1,clock_timestamp())`, scope)
	return err
}

func (s Store) Quota(ctx context.Context, id value.ID) (int, int64, error) {
	var count int
	var size int64
	err := s.tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(u.byte_size),0)::bigint FROM public.media_upload_sessions u
        LEFT JOIN public.case_media m ON m.upload_id=u.id WHERE u.case_id=$1 AND
        ((u.attached_id IS NULL AND u.expires_at>clock_timestamp()) OR m.processing_state <> 'deleted')`, pgtype.UUID(id)).Scan(&count, &size)
	return count, size, err
}

func (s Store) Stage(ctx context.Context, key string, owner, id value.ID) error {
	_, err := s.tx.Exec(ctx, `INSERT INTO public.media_object_cleanup(object_key,delete_after,write_until,owner_id,case_id)
        VALUES($1,clock_timestamp()+interval '5 minutes',clock_timestamp()+interval '5 minutes',$2,$3)`, key, pgtype.UUID(owner), pgtype.UUID(id))
	return err
}

// A zero lifetime keeps the derivative until the owning media is removed.
func (s Store) Retain(ctx context.Context, key string, lifetime time.Duration) error {
	tag, err := s.tx.Exec(ctx, `UPDATE public.media_object_cleanup SET delete_after=coalesce(
        clock_timestamp()+make_interval(secs=>NULLIF($2::integer,0)), 'infinity'::timestamptz)
        WHERE object_key=$1 AND cleanup_token IS NULL AND write_until>clock_timestamp()`, key, int(lifetime/time.Second))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("private object staging deadline passed")
	}
	return nil
}
