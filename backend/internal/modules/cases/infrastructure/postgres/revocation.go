package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func ids(in []pgtype.UUID) []value.ID {
	out := make([]value.ID, len(in))
	for i, id := range in {
		out[i] = value.ID(id)
	}
	return out
}

func dbIDs(in []value.ID) []pgtype.UUID {
	out := make([]pgtype.UUID, len(in))
	for i, id := range in {
		out[i] = pgtype.UUID(id)
	}
	return out
}

func (s Store) AssignedCases(ctx context.Context, responder value.ID) ([]value.ID, error) {
	rows, err := s.q.LockResponderAssignedCases(ctx, pgtype.UUID(responder))
	if err != nil {
		return nil, err
	}
	return ids(rows), nil
}

func (s Store) Incompatible(ctx context.Context, responder value.ID, locked []value.ID) ([]command.GrantRef, error) {
	rows, err := s.q.FindIncompatibleResponderAssignments(ctx, sqlc.FindIncompatibleResponderAssignmentsParams{ResponderID: pgtype.UUID(responder), LockedCaseIds: dbIDs(locked)})
	if err != nil {
		return nil, err
	}
	refs := make([]command.GrantRef, len(rows))
	for i, r := range rows {
		refs[i] = command.GrantRef{CaseID: value.ID(r.CaseID), AssignmentID: value.ID(r.AssignmentID)}
	}
	return refs, nil
}

func (s Store) ReleaseLocked(ctx context.Context, id, assignment, actor value.ID, change domain.Release, at time.Time) error {
	return NewAssignments(s.tx, pgtype.UUID(id), timestamp(at)).ReleaseLocked(ctx, pgtype.UUID(assignment), pgtype.UUID(actor), change)
}

func (s Store) RetireRestoredHolds(ctx context.Context, locked []value.ID) error {
	return retireRestoredHolds(ctx, s.tx, dbIDs(locked), pgtype.UUID{})
}

// Either the current profile's locked assignments or the reactivated region
// bound this update. No case locks are taken below a region lock.
func retireRestoredHolds(ctx context.Context, tx pgx.Tx, locked []pgtype.UUID, region pgtype.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE public.operator_tasks t SET resolved_at=statement_timestamp()
        WHERE t.kind='assignment_hold' AND t.resolved_at IS NULL
          AND (t.case_id=ANY($1::uuid[]) OR t.region_id=$2)
          AND EXISTS (SELECT 1 FROM public.case_assignments a
              JOIN public.responder_case_matches m ON m.case_id=a.case_id AND m.responder_id=a.responder_id
              WHERE a.case_id=t.case_id AND a.ended_at IS NULL)`, locked, region)
	return err
}
