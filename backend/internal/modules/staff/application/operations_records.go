package application

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type OperatorTask struct {
	ID        value.ID
	RegionID  value.ID
	Kind      string
	CaseID    value.ID
	CreatedAt *time.Time
	DueAt     *time.Time
	State     string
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
