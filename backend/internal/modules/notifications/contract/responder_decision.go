package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ResponderDecisionNotice identifies the persisted review and its recipient.
type ResponderDecisionNotice struct {
	ReviewID    value.ID
	ApplicantID value.ID
	ReviewedAt  time.Time
}

// RecordResponderDecision joins the caller's staff review transaction.
type RecordResponderDecision func(context.Context, ResponderDecisionNotice) error
