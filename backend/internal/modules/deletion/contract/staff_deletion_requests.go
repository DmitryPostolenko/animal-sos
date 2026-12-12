package contract

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffLockDeletionCaseResult struct {
	Region  value.ID
	Current int64
}
