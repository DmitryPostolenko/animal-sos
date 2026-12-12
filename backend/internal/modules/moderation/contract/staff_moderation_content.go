package contract

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffMediaState struct {
	ID          value.ID `json:"id"`
	Processing  string   `json:"processing_state"`
	Moderation  string   `json:"moderation_state"`
	Sensitivity string   `json:"sensitivity"`
}

type StaffMediaReviewItem struct {
	StaffMediaState
	CaseID    value.ID   `json:"case_id"`
	RegionID  value.ID   `json:"region_id"`
	CreatedAt *time.Time `json:"created_at"`
}

type StaffMediaReviewPageParams struct {
	GlobalScope bool
	Regions     []value.ID
	RegionID    value.ID
	State       string
	After       value.ID
	Limit       int
}

type StaffLockReviewMediaResult struct {
	ID          value.ID
	Processing  string
	Moderation  string
	Sensitivity string
}

type StaffApplyMediaDecisionResult struct {
	Processing  string
	Moderation  string
	Sensitivity string
}

type StaffLockMessageResult struct {
	ID        value.ID
	EventID   value.ID
	State     string
	UpdatedAt *time.Time
}

type StaffModerateMessageResult struct {
	State     string
	UpdatedAt *time.Time
}
