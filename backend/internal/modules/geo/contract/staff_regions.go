package contract

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffRegion struct {
	ID                  value.ID `json:"id"`
	Name                string   `json:"name"`
	Polygon             Polygon  `json:"polygon"`
	Enabled             bool     `json:"enabled"`
	Timezone            string   `json:"timezone"`
	OperatorHours       Hours    `json:"operator_hours"`
	Locale              string   `json:"locale"`
	PublicGridM         int      `json:"public_grid_m"`
	ResponderRadiusMaxM int      `json:"responder_radius_max_m"`
}

type StaffCreateRegionParams struct {
	Name                *string
	Geometry            *string
	Enabled             *bool
	Timezone            *string
	OperatorHours       *Hours
	Locale              *string
	PublicGridM         *int
	ResponderRadiusMaxM *int
}

type StaffUpdateRegionParams struct {
	ID                  value.ID
	Name                *string
	Geometry            *string
	Enabled             *bool
	Timezone            *string
	OperatorHours       *Hours
	Locale              *string
	PublicGridM         *int
	ResponderRadiusMaxM *int
}
