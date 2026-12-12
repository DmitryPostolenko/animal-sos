package model

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type SafeEvent struct {
	ID        value.ID  `json:"id"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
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
