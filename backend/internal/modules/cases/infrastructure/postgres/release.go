package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/domain"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Assignments) end(ctx context.Context, id pgtype.UUID, reason string) error {
	n, err := s.q.EndCaseAssignment(ctx, sqlc.EndCaseAssignmentParams{
		ID: id, EndedAt: s.at, EndReason: pgtype.Text{String: reason, Valid: true},
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrGrantChanged
	}
	return nil
}

// Release is called under the case lock. The outer transaction also owns
// the initiating profile, block, moderation or deletion write.
func (s Assignments) Release(ctx context.Context, assignment, actor domain.ID, change domain.Release) error {
	return s.ReleaseLocked(ctx, uuid(assignment), uuid(actor), change)
}

// ReleaseLocked preserves the actor's nullability. Replaying a case deletion
// has no staff identity. A present UUID, including the zero value, stays present.
func (s Assignments) ReleaseLocked(ctx context.Context, assignment, actor pgtype.UUID, change domain.Release) error {
	if err := s.end(ctx, assignment, change.Reason); err != nil {
		return err
	}
	if err := s.q.ApplyAssignmentTransition(ctx, sqlc.ApplyAssignmentTransitionParams{ID: s.caseID, Status: "open", At: s.at}); err != nil {
		return err
	}
	event, err := s.q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: s.caseID, AssignmentID: assignment, ActorID: actor,
		Type: "assignment_released", Visibility: "public", At: s.at,
	})
	if err != nil {
		return err
	}
	for _, kind := range change.Notices {
		if err := s.q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: kind, At: s.at}); err != nil {
			return err
		}
	}
	if err := s.q.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: s.at}); err != nil {
		return err
	}
	switch change.Initiator {
	case domain.ResponderRelease:
		return s.q.QueueVoluntaryRelease(ctx, s.caseID)
	case domain.StaffRelease:
		// Restricted cases have no public wave to take over from the old hold.
		return s.q.QueueRestrictedCoordination(ctx, s.caseID)
	}
	if change.Handoff {
		return s.q.QueueAssignmentHandoff(ctx, s.caseID)
	}
	return nil
}
