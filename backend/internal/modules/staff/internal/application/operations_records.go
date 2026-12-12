package application

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type OperatorTask struct {
	ID        value.ID   `json:"id"`
	RegionID  value.ID   `json:"region_id"`
	Kind      string     `json:"kind"`
	CaseID    value.ID   `json:"case_id"`
	CreatedAt *time.Time `json:"created_at"`
	DueAt     *time.Time `json:"due_at"`
	State     string     `json:"state"`
}

type TaskPageParams struct {
	GlobalScope bool
	Regions     []value.ID
	RegionID    value.ID
	Kind        string
	State       string
	After       value.ID
	Limit       int
}
