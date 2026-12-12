package contract

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ModerationHandoff struct {
	ID       value.ID
	RegionID value.ID
	Version  int64
}

type StaffBlock struct {
	ID        value.ID   `json:"id"`
	Blocker   value.ID   `json:"blocker_id"`
	Blocked   value.ID   `json:"blocked_id"`
	CreatedAt *time.Time `json:"created_at"`
}

type StaffBlockPageParams struct {
	ID          value.ID
	Position    value.ID
	GlobalScope bool
	Regions     []value.ID
	Limit       int
}

type StaffLockModerationAccountResult struct {
	ID          value.ID
	Status      string
	DisplayName *string
	Locale      *string
	CreatedAt   *time.Time
}

type StaffCheckStaffGrantsResult struct {
	Staff            bool
	AdminTarget      bool
	OtherActiveAdmin bool
}

type StaffInsertNoticeResult struct {
	Notice value.ID
	At     *time.Time
}
