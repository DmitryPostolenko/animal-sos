package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// OutboxAcknowledger closes the fenced case job in the caller's delivery
// transaction. A false result requires rolling back the delivery effects.
type OutboxAcknowledger interface {
	AcknowledgeCaseJob(ctx context.Context, p OutboxAcknowledgement) (bool, error)
}

type OutboxAcknowledgement struct {
	JobID, LeaseToken value.ID
	Outcome           OutboxOutcome
}

type OutboxOutcome string

const (
	OutboxDone       OutboxOutcome = "done"
	OutboxSuperseded OutboxOutcome = "superseded"
)
