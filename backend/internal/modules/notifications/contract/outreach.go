package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// CaseOutreach shares the scoped case transaction. No address or message text
// crosses the delivery boundary.
type CaseOutreach interface {
	Current(context.Context, value.ID) ([]ParticipantChannel, error)
	Post(context.Context, CasePrompt) (PromptReceipt, error)
}

type ParticipantChannel struct {
	TaskID    value.ID
	Recipient string
	NoticeID  value.ID
	Kind      string
	CreatedAt time.Time
	Reply     *string
}

type CasePrompt struct {
	CaseID, TaskID, ReplayID value.ID
	Recipient, Kind          string
}

type PromptReceipt struct {
	ID        value.ID
	CreatedAt time.Time
}
