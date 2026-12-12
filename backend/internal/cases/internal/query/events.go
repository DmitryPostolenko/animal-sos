package query

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

type SafeEvent struct {
	ID        pgtype.UUID `json:"id"`
	Type      string      `json:"type"`
	CreatedAt time.Time   `json:"created_at"`
}

type ParticipantEvent struct {
	SafeEvent
	ActorLabel  *string           `json:"actor_label"`
	Outcome     *string           `json:"outcome"`
	Observation *EventObservation `json:"observation"`
}

type EventObservation struct {
	Observations []string  `json:"observations"`
	ObservedAt   time.Time `json:"observed_at"`
	PrivateNote  *string   `json:"private_note"`
}

func ProjectParticipantEvent(row sqlc.ReadCaseEventPageRow) ParticipantEvent {
	result := ParticipantEvent{SafeEvent: ProjectSafeEvent(row), ActorLabel: textPointer(row.ActorLabel), Observation: projectEventObservation(row)}
	if row.EventOutcome != "" {
		result.Outcome = &row.EventOutcome
	}
	return result
}

func ProjectSafeEvent(row sqlc.ReadCaseEventPageRow) SafeEvent {
	return SafeEvent{ID: row.ID, Type: row.Type, CreatedAt: row.CreatedAt.Time.UTC()}
}

func projectEventObservation(row sqlc.ReadCaseEventPageRow) *EventObservation {
	if !row.ObservationID.Valid {
		return nil
	}
	return &EventObservation{
		Observations: row.Observations,
		ObservedAt:   row.ObservedAt.Time.UTC(),
		PrivateNote:  textPointer(row.PrivateNote),
	}
}
