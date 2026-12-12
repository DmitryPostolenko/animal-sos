package application

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type AuditEvent struct {
	ID         value.ID   `json:"id"`
	ActorID    value.ID   `json:"actor_id"`
	Action     string     `json:"action"`
	TargetType string     `json:"target_type"`
	TargetID   value.ID   `json:"target_id"`
	RegionID   value.ID   `json:"region_id"`
	Reason     *string    `json:"reason"`
	RequestID  value.ID   `json:"request_id"`
	CreatedAt  *time.Time `json:"created_at"`
}

type RecordAuditParams struct {
	ActorID    value.ID
	Action     string
	TargetType string
	TargetID   value.ID
	RegionID   value.ID
	Reason     string
}

type AuditPageParams struct {
	GlobalScope bool
	Regions     []value.ID
	RegionID    value.ID
	ActorID     value.ID
	Action      string
	TargetType  string
	TargetID    value.ID
	CreatedAt   *time.Time
	ID          value.ID
	Limit       int
}
