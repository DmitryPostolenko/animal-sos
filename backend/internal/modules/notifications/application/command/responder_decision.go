package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ResponderDecisionInbox interface {
	InsertResponderDecision(ctx context.Context, reviewID, recipientID value.ID, createdAt time.Time) error
}

// RecordResponderDecision only records the notice; the outer review owns commit.
func RecordResponderDecision(ctx context.Context, inbox ResponderDecisionInbox, notice contract.ResponderDecisionNotice) error {
	return inbox.InsertResponderDecision(ctx, notice.ReviewID, notice.ApplicantID, notice.ReviewedAt)
}
