package contract

import (
	"context"
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffQueueFilter struct {
	RegionID                  value.ID
	Status                    string
	Unassigned, Stale, Urgent bool
}

type StaffQueueItem struct {
	ID            value.ID  `json:"id"`
	RegionID      value.ID  `json:"region_id"`
	AnimalType    string    `json:"animal_type"`
	Situation     string    `json:"situation"`
	Status        string    `json:"status"`
	Urgency       string    `json:"urgency"`
	Version       int64     `json:"version"`
	Assigned      bool      `json:"assigned"`
	Stale         bool      `json:"stale"`
	UpdatedAt     time.Time `json:"updated_at"`
	ReviewPending bool      `json:"review_pending"`
}

type StaffLockedCase struct {
	ID, RegionID value.ID
	Status       string
	Version      int64
}

type StaffHistoryEntry struct {
	ID    value.ID
	Event json.RawMessage
}

type StaffCandidate struct {
	ResponderID value.ID `json:"responder_id"`
	DisplayName *string  `json:"display_name"`
}

type StaffReader interface {
	Queue(ctx context.Context, f StaffQueueFilter, after value.ID, limit int) ([]StaffQueueItem, error)
	Lock(ctx context.Context, write bool, ids ...value.ID) (map[value.ID]StaffLockedCase, error)
	Detail(ctx context.Context, id value.ID) (json.RawMessage, error)
	History(ctx context.Context, id, after value.ID, limit int) ([]StaffHistoryEntry, error)
	Candidates(ctx context.Context, id, after value.ID, limit int) ([]StaffCandidate, error)
}
