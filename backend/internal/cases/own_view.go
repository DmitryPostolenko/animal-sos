package cases

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/jackc/pgx/v5/pgtype"
)

func ownCaseView(ctx context.Context, queries *sqlc.Queries, id, author pgtype.UUID) (participantCase, error) {
	return participantDetail(ctx, queries, sqlc.ReadOwnCasePageParams{CaseID: id, AuthorID: author, PageSize: 1})
}

func assigneeView(ctx context.Context, queries *sqlc.Queries, id, actor, assignmentID pgtype.UUID) (participantCase, error) {
	return participantDetail(ctx, queries, sqlc.ReadOwnCasePageParams{
		CaseID: id, AuthorID: actor, Assignee: true, AssignmentID: assignmentID, PageSize: 1,
	})
}

func participantDetail(ctx context.Context, queries *sqlc.Queries, input sqlc.ReadOwnCasePageParams) (participantCase, error) {
	rows, err := queries.ReadOwnCasePage(ctx, input)
	if err != nil {
		return participantCase{}, err
	}
	if len(rows) == 0 {
		return participantCase{}, notFound
	}
	return projectOwnCase(rows[0]), nil
}

func projectOwnCase(row sqlc.ReadOwnCasePageRow) participantCase {
	result := participantCase{
		ID: row.ID, RegionID: row.RegionID, ReporterID: row.AuthorID, Version: row.Version,
		AnimalType: row.AnimalType, Situation: row.Situation, Status: row.Status,
		ObservedAt: row.ObservedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		District: textPointer(row.PublicArea), Observations: row.Observations, Urgency: row.Urgency,
		ResponseState: row.ResponseState, LocationUpdatedAt: timePointer(row.LocationUpdatedAt),
		PrivateLandmark: textPointer(row.PrivateLandmark), Description: textPointer(row.Description),
		ReporterIsNearby: row.ReporterIsNearby, RelatedCaseID: row.VisibleRelatedCaseID, DuplicateOfCaseID: row.VisibleDuplicateOfID,
		ClosedAt: timePointer(row.ClosedAt), Outcome: textPointer(row.Outcome),
		OutcomeNote: textPointer(row.OutcomeNote), CancelReason: textPointer(row.CancelReason),
		Media: row.ParticipantMedia,
	}
	if row.ReporterPhone != "" {
		result.ReporterPhone = &row.ReporterPhone
	}
	if row.AssignmentID.Valid {
		result.Assignment = &caseAssignment{
			ID: row.AssignmentID, ResponderID: row.ResponderID,
			ResponderDisplayName: textPointer(row.ResponderDisplayName), StartedAt: row.AssignedAt.Time.UTC(),
		}
		result.ResponseState = "assigned"
	}
	if row.ClosedAt.Valid {
		result.ResponseState = "closed"
	}
	result.Location = &exactLocation{Point: geo.Point{Lat: row.Lat, Lon: row.Lon}, Source: row.Source}
	if row.AccuracyM.Valid {
		result.Location.AccuracyM = &row.AccuracyM.Float64
	}
	if row.HasPublicPosition {
		result.ApproximatePoint = &geo.Point{Lat: row.PublicLat, Lon: row.PublicLon}
	}
	return result
}

func textPointer(text pgtype.Text) *string {
	if !text.Valid {
		return nil
	}
	return &text.String
}

func timePointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	stamp := value.Time.UTC()
	return &stamp
}
