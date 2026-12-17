package model

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type SafeEvent struct {
	ID        value.ID
	Type      string
	CreatedAt time.Time
}

type ParticipantEvent struct {
	SafeEvent
	ActorLabel  *string
	Outcome     *string
	Observation *EventObservation
}

type EventObservation struct {
	Observations []string
	ObservedAt   time.Time
	PrivateNote  *string
}
