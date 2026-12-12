package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func ProjectParticipantEvent(row sqlc.ReadCaseEventPageRow) model.ParticipantEvent {
	result := model.ParticipantEvent{SafeEvent: ProjectSafeEvent(row), ActorLabel: textPointer(row.ActorLabel), Observation: projectEventObservation(row)}
	if row.EventOutcome != "" {
		result.Outcome = &row.EventOutcome
	}
	return result
}

func ProjectSafeEvent(row sqlc.ReadCaseEventPageRow) model.SafeEvent {
	return model.SafeEvent{ID: value.ID(row.ID), Type: row.Type, CreatedAt: row.CreatedAt.Time.UTC()}
}

func projectEventObservation(row sqlc.ReadCaseEventPageRow) *model.EventObservation {
	if !row.ObservationID.Valid {
		return nil
	}
	return &model.EventObservation{
		Observations: row.Observations,
		ObservedAt:   row.ObservedAt.Time.UTC(),
		PrivateNote:  textPointer(row.PrivateNote),
	}
}
