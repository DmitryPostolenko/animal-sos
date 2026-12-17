package application

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type AuditEvent struct {
	ID         value.ID
	ActorID    value.ID
	Action     string
	TargetType string
	TargetID   value.ID
	RegionID   value.ID
	Reason     *string
	RequestID  value.ID
	CreatedAt  *time.Time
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
