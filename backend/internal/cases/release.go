package cases

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Revocation = domain.Revocation

const (
	ParticipantSuspended = domain.Suspended
	DeletionRequested    = domain.Deletion
	VisibilityModerated  = domain.Hidden
)

// RevokeAssignment runs inside the transaction that invalidated the grant.
func RevokeAssignment(ctx context.Context, tx pgx.Tx, id, assignment, actor pgtype.UUID, cause Revocation, at pgtype.Timestamptz) error {
	change, err := cause.Release()
	if err != nil {
		return caseDomainProblem(err)
	}
	return releaseLocked(ctx, tx, id, assignment, actor, change, at)
}

func releaseLocked(ctx context.Context, tx pgx.Tx, id, assignment, actor pgtype.UUID, change domain.Release, at pgtype.Timestamptz) error {
	if !assignment.Valid {
		return caseAssignmentChanged
	}
	store := postgres.NewAssignments(tx, id, at)
	return caseDomainProblem(store.Release(ctx, assignment.Bytes, actor.Bytes, change))
}
