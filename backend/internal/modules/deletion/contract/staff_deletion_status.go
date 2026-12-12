package contract

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffDeletionPageParams struct {
	GlobalScope bool
	Regions     []value.ID
	RegionID    value.ID
	Status      string
	After       value.ID
	Limit       int
}
