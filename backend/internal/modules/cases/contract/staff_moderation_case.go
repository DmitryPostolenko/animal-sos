package contract

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffModerateCaseParams struct {
	ID             value.ID
	NextVisibility string
	NextState      string
	At             *time.Time
	Relisted       bool
}

type StaffReadCaseModerationResult struct {
	Visibility string
	State      string
	Animal     string
	Situation  string
	Lat        float64
	Lon        float64
}
