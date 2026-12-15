package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres/staff"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// These operations are also used in Staff's account suspension workflow.
type visibilityCoordination interface {
	Assignment(context.Context, value.ID) (value.ID, error)
	Clock(context.Context) (time.Time, error)
	Handoff(context.Context, value.ID) error
}

type VisibilityStore struct {
	visibilityCoordination
	tx pgx.Tx
}

func BindVisibility(tx pgx.Tx) VisibilityStore {
	return VisibilityStore{visibilityCoordination: staff.Bind(tx), tx: tx}
}

func (s VisibilityStore) ReadCaseModeration(ctx context.Context, id value.ID) (command.VisibilitySnapshot, error) {
	row := s.tx.QueryRow(ctx, `SELECT c.visibility,c.moderation_state,c.animal_type,c.situation,
		ST_Y(l.exact_position::geometry),ST_X(l.exact_position::geometry)
		FROM public.cases c JOIN public.case_locations l ON l.case_id=c.id WHERE c.id=$1`, pgtype.UUID(id))
	var out command.VisibilitySnapshot
	err := row.Scan(&out.Visibility, &out.State, &out.Animal, &out.Situation, &out.Exact.Lat, &out.Exact.Lon)
	return out, dbtx.Result(err)
}

func (s VisibilityStore) ModerateCase(ctx context.Context, p command.VisibilityUpdate) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.cases SET visibility=$2,moderation_state=$3,updated_at=$4,
		version=version+1, dispatch_generation=dispatch_generation+CASE WHEN $5::boolean THEN 1 ELSE 0 END WHERE id=$1`, pgtype.UUID(p.ID), p.Visibility, p.State, &p.At, p.Relisted)
	return err
}

func (s VisibilityStore) ChangeVisibility(ctx context.Context, id value.ID, point *geo.Point) error {
	var lat, lon *float64
	if point != nil {
		lat, lon = &point.Lat, &point.Lon
	}
	_, err := s.tx.Exec(ctx, `UPDATE public.case_locations SET public_position=
		ST_SetSRID(ST_MakePoint($2::double precision,$3::double precision),4326)::geography WHERE case_id=$1`, pgtype.UUID(id), lon, lat)
	return err
}

func (s VisibilityStore) RecordModeration(ctx context.Context, id, actor value.ID, at time.Time) (value.ID, error) {
	event, err := sqlc.New(s.tx).InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{CaseID: pgtype.UUID(id), ActorID: pgtype.UUID(actor), Type: "case_moderated", Visibility: "staff", At: pgtype.Timestamptz{Time: at, Valid: true}})
	return value.ID(event), err
}

func (s VisibilityStore) Dispatch(ctx context.Context, event value.ID, at time.Time) error {
	return sqlc.New(s.tx).EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: pgtype.UUID(event), AvailableAt: pgtype.Timestamptz{Time: at, Valid: true}})
}
