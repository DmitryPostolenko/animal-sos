package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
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
