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
