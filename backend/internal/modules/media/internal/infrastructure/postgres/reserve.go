package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Previous(ctx context.Context, owner value.ID, hash []byte) (command.Reservation, []byte, bool, error) {
	var id pgtype.UUID
	var u command.Reservation
	var digest []byte
	var live bool
	err := s.tx.QueryRow(ctx, `SELECT id,quarantine_key,expires_at,command_digest,expires_at>clock_timestamp()
            FROM public.media_upload_sessions WHERE owner_id=$1 AND create_key=$2`, pgtype.UUID(owner), hash).Scan(&id, &u.Raw, &u.Expires, &digest, &live)
	if errors.Is(err, pgx.ErrNoRows) {
		return command.Reservation{}, nil, false, nil
	}
	u.ID = value.ID(id)
	return u, digest, live, err
}

func (s Store) Create(ctx context.Context, p command.ReserveInput) (command.Reservation, error) {
	var id pgtype.UUID
	u := command.Reservation{Raw: p.Raw}
	err := s.tx.QueryRow(ctx, `INSERT INTO public.media_upload_sessions
            (case_id,owner_id,create_key,command_digest,content_type,byte_size,sensitivity,suspected_cruelty,quarantine_key,expires_at)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,date_trunc('second',clock_timestamp())+interval '10 minutes')
            RETURNING id,expires_at`, pgtype.UUID(p.Case), pgtype.UUID(p.Owner), p.Key, p.Digest, p.Input.ContentType, p.Input.ByteSize, p.Input.Sensitivity, p.Input.SuspectedCruelty, p.Raw).Scan(&id, &u.Expires)
	u.ID = value.ID(id)
	return u, err
}

func (s Store) Schedule(ctx context.Context, u command.Reservation, owner, id value.ID) error {
	_, err := s.tx.Exec(ctx, `INSERT INTO public.media_object_cleanup(object_key,delete_after,write_until,sweep_until,owner_id,case_id)
            VALUES($1,$2::timestamptz+interval '1 minute',$2,$2::timestamptz+interval '48 hours',$3,$4)`, u.Raw, u.Expires, pgtype.UUID(owner), pgtype.UUID(id))
	return err
}
