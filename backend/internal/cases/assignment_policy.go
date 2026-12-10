package cases

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

// RevokeIncompatibleResponderAssignments applies a staff eligibility decision in
// the same transaction that updated and locked the responder profile.
func RevokeIncompatibleResponderAssignments(ctx context.Context, queries *sqlc.Queries, responderID, actorID pgtype.UUID) error {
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
		if err := releaseAssignmentWithNotices(ctx, queries, assignment.CaseID, assignment.AssignmentID, actorID,
			"eligibility_changed", at, "case_assignment_released", "operator_eligibility_changed"); err != nil {
			return err
		}
		if err := queries.QueueAssignmentHandoff(ctx, assignment.CaseID); err != nil {
			return err
		}
	}
	return nil
}
