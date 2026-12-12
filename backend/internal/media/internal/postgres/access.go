package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func ReadCaseAccess(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT c.id FROM public.cases c JOIN public.case_media m ON m.case_id=c.id
        WHERE m.id=$1 FOR SHARE OF c`, id)
}

func ReadMediaAccess(ctx context.Context, tx pgx.Tx, id pgtype.UUID, caseID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT coalesce(processed_key,''), coalesce(preview_key,'') FROM public.case_media
        WHERE id=$1 AND case_id=$2 FOR SHARE`, id, caseID)
}

func ReadMobileMedia(ctx context.Context, tx pgx.Tx, actor pgtype.UUID, caseID pgtype.UUID, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT processing_state,assignment_id,warning_required,stream_required
        FROM public.mobile_case_media($1,$2) WHERE id=$3`, actor, caseID, id)
}

type GrantMediaParams struct {
	Family       pgtype.UUID
	ID           pgtype.UUID
	Assignment   pgtype.UUID
	Rendition    string
	Acknowledged bool
	Expires      time.Time
}

func GrantMedia(ctx context.Context, tx pgx.Tx, p GrantMediaParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.mobile_media_grants AS g
            (family_id,media_id,assignment_id,rendition,warning_acknowledged,expires_at) VALUES($1,$2,$3,$4,$5,$6)
            ON CONFLICT (family_id,media_id) DO UPDATE SET assignment_id=excluded.assignment_id,
            rendition=excluded.rendition,warning_acknowledged=excluded.warning_acknowledged,expires_at=excluded.expires_at
            WHERE g.expires_at<=clock_timestamp() OR (g.assignment_id IS NOT DISTINCT FROM excluded.assignment_id
            AND g.rendition=excluded.rendition)`, p.Family, p.ID, p.Assignment, p.Rendition, p.Acknowledged, p.Expires)
}

func ReadGrant(ctx context.Context, tx pgx.Tx, family pgtype.UUID, id pgtype.UUID, assignment pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT rendition FROM public.mobile_media_grants WHERE family_id=$1 AND media_id=$2
            AND assignment_id IS NOT DISTINCT FROM $3::uuid AND warning_acknowledged AND expires_at>clock_timestamp()
            FOR SHARE`, family, id, assignment)
}

func LockDeletionCase(ctx context.Context, tx pgx.Tx, id pgtype.UUID, actor pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT case_id FROM public.case_media WHERE id=$1 AND owner_id=$2`, id, actor)
}

func LockDeletionMedia(ctx context.Context, tx pgx.Tx, id pgtype.UUID, caseID pgtype.UUID, actor pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT processing_state FROM public.case_media WHERE id=$1 AND case_id=$2 AND owner_id=$3 FOR UPDATE`, id, caseID, actor)
}

func DeleteMedia(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.case_media SET processing_state='deleted' WHERE id=$1`, id)
}
