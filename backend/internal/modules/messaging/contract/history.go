package contract

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var ErrInvalidCursor = errors.New("invalid message cursor")

type Message struct {
	ID           value.ID  `json:"id"`
	SenderID     value.ID  `json:"sender_id"`
	PlainText    string    `json:"plain_text"`
	SentAt       time.Time `json:"sent_at"`
	AssignmentID value.ID  `json:"assignment_id"`
}

type Page struct {
	Items       []Message `json:"items"`
	NextCursor  *string   `json:"next_cursor"`
	AfterCursor string    `json:"after_cursor"`
}

// StaffHistory expects a locked, authorized case. Audit the read in the caller's transaction.
type StaffHistory func(ctx context.Context, scope string, id value.ID, after string, limit int) (Page, error)

type ReportedMessage struct {
	ID        value.ID
	PlainText string
	SentAt    time.Time
}

// StaffReportMessage reads one target after Staff locks the report and its
// current case. Staff must audit the read before committing that transaction.
type StaffReportMessage func(ctx context.Context, caseID, messageID value.ID) (ReportedMessage, error)
