// Package postgres implements the case module's transaction-bound persistence.
package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type Assignments struct {
	q      *sqlc.Queries
	caseID pgtype.UUID
	at     pgtype.Timestamptz
}

// NewAssignments requires a transaction, never a pool. The account, profile,
// interaction pair and case must already be locked in that order.
func NewAssignments(tx pgx.Tx, caseID pgtype.UUID, at pgtype.Timestamptz) Assignments {
	return Assignments{q: sqlc.New(tx), caseID: caseID, at: at}
}

func uuid(id domain.ID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func (s Assignments) Eligible(ctx context.Context, responder domain.ID) (bool, error) {
	return s.q.MayClaimCase(ctx, sqlc.MayClaimCaseParams{CaseID: s.caseID, ResponderID: uuid(responder)})
}

func (s Assignments) Active(ctx context.Context) (*domain.Assignment, error) {
	row, err := s.q.ReadActiveCaseAssignment(ctx, s.caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Assignment{ID: row.ID.Bytes, Responder: row.ResponderID.Bytes}, nil
}

func (s Assignments) Award(ctx context.Context, award application.Award) (domain.ID, error) {
	actor := uuid(award.Actor)
	if award.Previous != nil {
		// Replacement has two events but only one case revision. Never reopen
		// the case or enqueue dispatch between the grants.
		previous := uuid(award.Previous.ID)
		n, err := s.q.EndCaseAssignment(ctx, sqlc.EndCaseAssignmentParams{
			ID: previous, EndedAt: s.at, EndReason: pgtype.Text{String: "staff_reassignment", Valid: true},
		})
		if err != nil {
			return domain.ID{}, err
		}
		if n != 1 {
			return domain.ID{}, errors.New("locked staff assignment missing")
		}
		if err := s.notice(ctx, previous, actor, "assignment_released", "case_assignment_released"); err != nil {
			return domain.ID{}, err
		}
	}
	id, err := s.q.InsertCaseAssignment(ctx, sqlc.InsertCaseAssignmentParams{
		CaseID: s.caseID, ResponderID: uuid(award.Responder), StartedAt: s.at,
	})
	if err != nil {
		var conflict *pgconn.PgError
		if errors.As(err, &conflict) && conflict.ConstraintName == "case_assignments_one_active" {
			return domain.ID{}, domain.ErrAssigned
		}
		return domain.ID{}, err
	}
	if err := s.q.ApplyAssignmentTransition(ctx, sqlc.ApplyAssignmentTransitionParams{
		ID: s.caseID, Status: "accepted", At: s.at,
	}); err != nil {
		return domain.ID{}, err
	}
	if err := s.notice(ctx, id, actor, "assigned", "case_assigned"); err != nil {
		return domain.ID{}, err
	}
	return id.Bytes, nil
}

func (s Assignments) notice(ctx context.Context, assignment, actor pgtype.UUID, eventType, kind string) error {
	event, err := s.q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: s.caseID, AssignmentID: assignment, ActorID: actor, Type: eventType, Visibility: "public", At: s.at,
	})
	if err != nil {
		return err
	}
	return s.q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: kind, At: s.at})
}
