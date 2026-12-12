package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func scanState(row pgx.Row) (command.State, error) {
	var state command.State
	var id pgtype.UUID
	err := row.Scan(&id, &state.ProcessingState, &state.ModerationState, &state.Sensitivity)
	state.ID = value.ID(id)
	return state, err
}

func (s Store) Inspect(ctx context.Context, id, owner value.ID) (command.Snapshot, error) {
	var b command.Snapshot
	var caseID pgtype.UUID
	upload, account := pgtype.UUID(id), pgtype.UUID(owner)
	if err := s.tx.QueryRow(ctx, `SELECT case_id FROM public.media_upload_sessions WHERE id=$1 AND owner_id=$2`, upload, account).Scan(&caseID); err != nil {
		return b, missing(err)
	}
	b.Case = value.ID(caseID)
	active, err := s.Reporter(ctx, b.Case, owner)
	if err != nil {
		return b, err
	}
	b.Active = active
	err = s.tx.QueryRow(ctx, `SELECT quarantine_key,content_type,byte_size,sensitivity,expires_at>clock_timestamp(),attached_id IS NOT NULL
        FROM public.media_upload_sessions WHERE id=$1 AND case_id=$2 AND owner_id=$3 FOR UPDATE`, upload, caseID, account).Scan(&b.Raw, &b.MIME, &b.Size, &b.Sensitivity, &b.Live, &b.Attached)
	if err != nil {
		return b, missing(err)
	}
	state, err := scanState(s.tx.QueryRow(ctx, `SELECT id,processing_state,moderation_state,sensitivity FROM public.case_media WHERE upload_id=$1 FOR UPDATE`, upload))
	if errors.Is(err, pgx.ErrNoRows) {
		return b, nil
	}
	b.State = state
	return b, err
}

func (s Store) Conflicts(ctx context.Context, owner value.ID, key []byte, id value.ID) (bool, error) {
	var ok bool
	err := s.tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.media_completion_keys WHERE owner_id=$1 AND key_digest=$2
        AND upload_id<>$3 AND expires_at>clock_timestamp())`, pgtype.UUID(owner), key, pgtype.UUID(id)).Scan(&ok)
	return ok, err
}

func (s Store) Recorded(ctx context.Context, owner value.ID, key []byte, id value.ID) (bool, error) {
	var ok bool
	err := s.tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.media_completion_keys WHERE owner_id=$1
        AND key_digest=$2 AND upload_id=$3 AND expires_at>clock_timestamp())`, pgtype.UUID(owner), key, pgtype.UUID(id)).Scan(&ok)
	return ok, err
}

func (s Store) Record(ctx context.Context, owner value.ID, key []byte, id value.ID) error {
	_, err := s.tx.Exec(ctx, `INSERT INTO public.media_completion_keys(owner_id,key_digest,upload_id) VALUES($1,$2,$3)
        ON CONFLICT(owner_id,key_digest) DO UPDATE SET upload_id=excluded.upload_id,expires_at=excluded.expires_at
        WHERE media_completion_keys.expires_at<=clock_timestamp()`, pgtype.UUID(owner), key, pgtype.UUID(id))
	return err
}

func (s Store) Attach(ctx context.Context, id, owner value.ID, src command.Source, key string) (command.State, error) {
	state, err := scanState(s.tx.QueryRow(ctx, `INSERT INTO public.case_media(upload_id,case_id,owner_id,source_key,sensitivity)
                VALUES($1,$2,$3,$4,$5) RETURNING id,processing_state,moderation_state,sensitivity`, pgtype.UUID(id), pgtype.UUID(src.Case), pgtype.UUID(owner), key, src.Sensitivity))
	if err != nil {
		return command.State{}, err
	}
	_, err = s.tx.Exec(ctx, `UPDATE public.media_upload_sessions SET attached_id=$2 WHERE id=$1`, pgtype.UUID(id), pgtype.UUID(state.ID))
	return state, err
}
