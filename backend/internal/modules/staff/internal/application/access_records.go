package application

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type RoleScope struct {
	Role     string   `json:"role"`
	RegionID value.ID `json:"region_id"`
}
