package cases

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// RevokeIncompatibleResponderAssignments applies a staff eligibility decision in
// the same transaction that updated and locked the responder profile.
func RevokeIncompatibleResponderAssignments(ctx context.Context, tx pgx.Tx, responderID, actorID pgtype.UUID) error {
	queries := sqlc.New(tx)
	caseIDs, err := queries.LockResponderAssignedCases(ctx, responderID)
	if err != nil || len(caseIDs) == 0 {
		return err
	}
	// Take a fresh snapshot after locking the cases. A concurrent release may
	// have ended an assignment while the locks were being acquired.
	assignments, err := queries.FindIncompatibleResponderAssignments(ctx, sqlc.FindIncompatibleResponderAssignmentsParams{
		ResponderID: responderID, LockedCaseIds: caseIDs,
	})
	if err != nil || len(assignments) == 0 {
		return err
	}
	at, err := queries.CasePublicationClock(ctx)
	if err != nil {
		return err
	}
	for _, assignment := range assignments {
		if err := RevokeAssignment(ctx, tx, assignment.CaseID, assignment.AssignmentID, actorID, domain.EligibilityLost, at); err != nil {
			return err
		}
	}
	return nil
}
