package postgres

import (
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestProjectionFields(t *testing.T) {
	rowID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	eligible := ProjectEligible(sqlc.ReadEligibleResponderCasesRow{
		ID: rowID, AnimalType: "cat", PublicLon: 2, PublicLat: 1, HasPublicPosition: true, PublicDistanceM: 3, Version: 4,
	})
	if eligible.ID.Bytes != rowID.Bytes || eligible.AnimalType != "cat" || eligible.ApproximatePoint == nil ||
		eligible.ApproximatePoint.Lat != 1 || eligible.ApproximatePoint.Lon != 2 || eligible.ApproximateDistanceM == nil ||
		*eligible.ApproximateDistanceM != 3 || eligible.Version != 4 {
		t.Fatal("eligible row no longer maps to the expected public projection")
	}
	closed := ProjectClosed(sqlc.ReadClosedAssigneeCasesRow{ID: rowID, Status: "completed", Outcome: pgtype.Text{String: "handed_over", Valid: true}})
	if closed.ID.Bytes != rowID.Bytes || closed.Status != "completed" || closed.Outcome == nil || *closed.Outcome != "handed_over" ||
		closed.CancelReason != nil {
		t.Fatal("closed row no longer maps to the expected projection")
	}
	row := sqlc.ReadCaseEventPageRow{
		EventOutcome: "handed_over", ActorLabel: pgtype.Text{String: "DEMO", Valid: true},
		ObservationID: pgtype.UUID{Valid: true}, PrivateNote: pgtype.Text{String: "DEMO", Valid: true},
	}
	participant := ProjectParticipantEvent(row)
	if participant.Outcome == nil || *participant.Outcome != row.EventOutcome || participant.ActorLabel == nil ||
		participant.Observation == nil || participant.Observation.PrivateNote == nil || *participant.Observation.PrivateNote != row.PrivateNote.String {
		t.Fatal("participant event lost authorized details")
	}
}
