package command

import (
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// JSON names and field order are part of the stored request digests.
type Submission struct {
	DisplayName      string              `json:"display_name"`
	OrganizationName *string             `json:"organization_name"`
	Contact          application.Contact `json:"verification_contact"`
	RegionID         value.ID            `json:"region_id"`
	AreaCenter       *geo.Point          `json:"area_center"`
	RadiusM          int32               `json:"radius_m"`
	AnimalTypes      []string            `json:"animal_types"`
	Capabilities     []string            `json:"requested_capabilities"`
	Availability     string              `json:"availability"`
}

type Patch struct {
	AreaCenter   *geo.Point               `json:"area_center"`
	RadiusM      *int32                   `json:"radius_m"`
	Availability *string                  `json:"availability"`
	Preferences  *application.Preferences `json:"notification_preferences"`
}

type Onboarding struct {
	Intent       string     `json:"usage_intent"`
	RegionID     value.ID   `json:"region_id"`
	AreaCenter   *geo.Point `json:"area_center"`
	RadiusM      *int32     `json:"radius_m"`
	Availability *string    `json:"availability"`
}
