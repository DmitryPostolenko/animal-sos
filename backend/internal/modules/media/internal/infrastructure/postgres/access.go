package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

// Lock the owning case before the attachment. Release and moderation
// then serialize with the last mobile permission check.
func (s Store) Resolve(ctx context.Context, actor, id value.ID) (application.Derivative, error) {
	var item application.Derivative
	var caseID, assignment pgtype.UUID
	mediaID := pgtype.UUID(id)
	err := s.tx.QueryRow(ctx, `SELECT c.id FROM public.cases c JOIN public.case_media m ON m.case_id=c.id
        WHERE m.id=$1 FOR SHARE OF c`, mediaID).Scan(&caseID)
	if err != nil {
		return item, missing(err)
	}
	err = s.tx.QueryRow(ctx, `SELECT coalesce(processed_key,''), coalesce(preview_key,'') FROM public.case_media
        WHERE id=$1 AND case_id=$2 FOR SHARE`, mediaID, caseID).Scan(&item.Processed, &item.Preview)
	if err != nil {
		return item, missing(err)
	}
	err = s.tx.QueryRow(ctx, `SELECT processing_state,assignment_id,warning_required,stream_required
        FROM public.mobile_case_media($1,$2) WHERE id=$3`, pgtype.UUID(actor), caseID, mediaID).Scan(&item.State, &assignment, &item.Warning, &item.Stream)
	item.Assignment = value.ID(assignment)
	return item, missing(err)
}

func (s Store) Grant(ctx context.Context, p command.Grant) (bool, error) {
	tag, err := s.tx.Exec(ctx, `INSERT INTO public.mobile_media_grants AS g
            (family_id,media_id,assignment_id,rendition,warning_acknowledged,expires_at) VALUES($1,$2,$3,$4,$5,$6)
            ON CONFLICT (family_id,media_id) DO UPDATE SET assignment_id=excluded.assignment_id,
            rendition=excluded.rendition,warning_acknowledged=excluded.warning_acknowledged,expires_at=excluded.expires_at
            WHERE g.expires_at<=clock_timestamp() OR (g.assignment_id IS NOT DISTINCT FROM excluded.assignment_id
            AND g.rendition=excluded.rendition)`, pgtype.UUID(p.Family), pgtype.UUID(p.ID), pgtype.UUID(p.Assignment), p.Rendition, p.Acknowledged, p.Expires)
	return tag.RowsAffected() == 1, err
}

func (s Store) Rendition(ctx context.Context, family, id, assignment value.ID) (string, error) {
	var rendition string
	err := s.tx.QueryRow(ctx, `SELECT rendition FROM public.mobile_media_grants WHERE family_id=$1 AND media_id=$2
            AND assignment_id IS NOT DISTINCT FROM $3::uuid AND warning_acknowledged AND expires_at>clock_timestamp()
            FOR SHARE`, pgtype.UUID(family), pgtype.UUID(id), pgtype.UUID(assignment)).Scan(&rendition)
	return rendition, missing(err)
}

func (s Store) LockDeletion(ctx context.Context, id, actor value.ID) (string, error) {
	var caseID pgtype.UUID
	var state string
	err := s.tx.QueryRow(ctx, `SELECT case_id FROM public.case_media WHERE id=$1 AND owner_id=$2`, pgtype.UUID(id), pgtype.UUID(actor)).Scan(&caseID)
	if err != nil {
		return "", missing(err)
	}
	if _, err = s.Reporter(ctx, value.ID(caseID), actor); err != nil {
		return "", err
	}
	err = s.tx.QueryRow(ctx, `SELECT processing_state FROM public.case_media WHERE id=$1 AND case_id=$2 AND owner_id=$3 FOR UPDATE`, pgtype.UUID(id), caseID, pgtype.UUID(actor)).Scan(&state)
	return state, missing(err)
}

func (s Store) Delete(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.case_media SET processing_state='deleted' WHERE id=$1`, pgtype.UUID(id))
	return err
}
