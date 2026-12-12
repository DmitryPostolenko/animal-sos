package staff

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) ReadCaseModeration(ctx context.Context, id value.ID) (contract.StaffReadCaseModerationResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT c.visibility,c.moderation_state,c.animal_type,c.situation,
		ST_Y(l.exact_position::geometry),ST_X(l.exact_position::geometry)
		FROM public.cases c JOIN public.case_locations l ON l.case_id=c.id WHERE c.id=$1`, pgtype.UUID(id))
	var out contract.StaffReadCaseModerationResult
	err := row.Scan(&out.Visibility, &out.State, &out.Animal, &out.Situation, &out.Lat, &out.Lon)
	return out, dbtx.Result(err)
}

func (s Store) ModerateCase(ctx context.Context, p contract.StaffModerateCaseParams) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.cases SET visibility=$2,moderation_state=$3,updated_at=$4,
		version=version+1, dispatch_generation=dispatch_generation+CASE WHEN $5::boolean THEN 1 ELSE 0 END WHERE id=$1`, pgtype.UUID(p.ID), p.NextVisibility, p.NextState, p.At, p.Relisted)
	return err
}

func (s Store) ChangeVisibility(ctx context.Context, id value.ID, lon *float64, lat *float64) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.case_locations SET public_position=
		ST_SetSRID(ST_MakePoint($2::double precision,$3::double precision),4326)::geography WHERE case_id=$1`, pgtype.UUID(id), lon, lat)
	return err
}

func (s Store) Assignment(ctx context.Context, id value.ID) (value.ID, error) {
	a, err := sqlc.New(s.tx).ReadActiveCaseAssignment(ctx, pgtype.UUID(id))
	return value.ID(a.ID), dbtx.Result(err)
}

func (s Store) Clock(ctx context.Context) (time.Time, error) {
	at, err := sqlc.New(s.tx).CasePublicationClock(ctx)
	return at.Time, err
}

func (s Store) RecordModeration(ctx context.Context, id, actor value.ID, at time.Time) (value.ID, error) {
	event, err := sqlc.New(s.tx).InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{CaseID: pgtype.UUID(id), ActorID: pgtype.UUID(actor), Type: "case_moderated", Visibility: "staff", At: pgtype.Timestamptz{Time: at, Valid: true}})
	return value.ID(event), err
}

func (s Store) Handoff(ctx context.Context, id value.ID) error {
	return sqlc.New(s.tx).QueueAssignmentHandoff(ctx, pgtype.UUID(id))
}

func (s Store) Dispatch(ctx context.Context, event value.ID, at time.Time) error {
	return sqlc.New(s.tx).EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: pgtype.UUID(event), AvailableAt: pgtype.Timestamptz{Time: at, Valid: true}})
}
