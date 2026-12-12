package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func ReadCaseModeration(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT c.visibility,c.moderation_state,c.animal_type,c.situation,
		ST_Y(l.exact_position::geometry),ST_X(l.exact_position::geometry)
		FROM public.cases c JOIN public.case_locations l ON l.case_id=c.id WHERE c.id=$1`, id)
}

type ModerateCaseParams struct {
	ID             pgtype.UUID
	NextVisibility string
	NextState      string
	At             pgtype.Timestamptz
	Relisted       bool
}

func ModerateCase(ctx context.Context, tx pgx.Tx, p ModerateCaseParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.cases SET visibility=$2,moderation_state=$3,updated_at=$4,
		version=version+1, dispatch_generation=dispatch_generation+CASE WHEN $5::boolean THEN 1 ELSE 0 END WHERE id=$1`, p.ID, p.NextVisibility, p.NextState, p.At, p.Relisted)
}

func ChangeVisibility(ctx context.Context, tx pgx.Tx, id pgtype.UUID, lon *float64, lat *float64) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.case_locations SET public_position=
		ST_SetSRID(ST_MakePoint($2::double precision,$3::double precision),4326)::geography WHERE case_id=$1`, id, lon, lat)
}
