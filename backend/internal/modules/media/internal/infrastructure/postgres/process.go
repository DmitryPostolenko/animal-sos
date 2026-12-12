package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Jobs struct{ Pool *pgxpool.Pool }

func (s Jobs) Work(ctx context.Context, fn func(context.Context, job.Queue) error) error {
	return unitofwork.Run(ctx, s.Pool, func(ctx context.Context, tx pgx.Tx) error {
		return fn(ctx, Store{tx: tx})
	})
}

func (s Store) Claim(ctx context.Context) (*job.Task, error) {
	var t job.Task
	var id, caseID, owner, upload pgtype.UUID
	err := s.tx.QueryRow(ctx, `SELECT m.id,m.case_id,m.owner_id,m.upload_id,m.source_key,m.attempts,u.content_type,u.byte_size
        FROM public.case_media m JOIN public.media_upload_sessions u ON u.id=m.upload_id
        WHERE (m.processing_state='queued' AND m.available_at<=clock_timestamp())
           OR (m.processing_state='processing' AND m.lease_until<=clock_timestamp())
        ORDER BY m.available_at,m.id LIMIT 1 FOR UPDATE OF m SKIP LOCKED`).Scan(&id, &caseID, &owner, &upload, &t.Photo.Source, &t.Attempts, &t.Photo.MIME, &t.Photo.Size)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.ID, t.Case, t.Owner, t.Upload = value.ID(id), value.ID(caseID), value.ID(owner), value.ID(upload)
	return &t, nil
}

func (s Store) Exhaust(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.case_media SET processing_state='failed',lease_until=NULL,lease_token=NULL WHERE id=$1`, pgtype.UUID(id))
	return err
}

func (s Store) Lease(ctx context.Context, t job.Task) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.case_media SET attempts=$2,lease_token=$3,lease_until=clock_timestamp()+interval '60 seconds',
        processing_state='processing' WHERE id=$1`, pgtype.UUID(t.ID), t.Attempts, pgtype.UUID(t.Token))
	return err
}

func (s Store) Lock(ctx context.Context, t job.Task) (job.Locks, error) {
	var out job.Locks
	owner, caseID := pgtype.UUID(t.Owner), pgtype.UUID(t.Case)
	err := s.tx.QueryRow(ctx, `SELECT status='active' FROM public.identity_accounts WHERE id=$1 FOR SHARE`, owner).Scan(&out.OwnerActive)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	err = s.tx.QueryRow(ctx, `SELECT author_id=$2 AND closed_at IS NULL AND visibility<>'hidden' FROM public.cases
        WHERE id=$1 FOR SHARE`, caseID, owner).Scan(&out.CaseActive)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	err = s.tx.QueryRow(ctx, `SELECT m.moderation_state<>'blocked' AND u.attached_id=m.id FROM public.case_media m
        JOIN public.media_upload_sessions u ON u.id=m.upload_id WHERE m.id=$1 AND m.case_id=$2 AND m.owner_id=$3 AND u.id=$4
        AND m.processing_state='processing' AND m.lease_token=$5 AND m.lease_until>clock_timestamp() FOR UPDATE OF m,u`, pgtype.UUID(t.ID), caseID, owner, pgtype.UUID(t.Upload), pgtype.UUID(t.Token)).Scan(&out.Allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	out.Current = err == nil
	return out, err
}

func (s Store) Finish(ctx context.Context, t job.Task, state string, processed, preview *string, delay int) (bool, error) {
	tag, err := s.tx.Exec(ctx, `UPDATE public.case_media SET processing_state=$2,processed_key=$3,preview_key=$4,
        lease_token=NULL,lease_until=NULL,available_at=clock_timestamp()+make_interval(secs=>$5)
        WHERE id=$1 AND lease_token=$6 AND lease_until>clock_timestamp()`, pgtype.UUID(t.ID), state, processed, preview, delay, pgtype.UUID(t.Token))
	return tag.RowsAffected() == 1, err
}
