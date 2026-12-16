// Package fingerprint contains the fixed JSON shapes for stored v1 command
// digests. HTTP encoding and validation are independent of these shapes.
package fingerprint

import (
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Contact struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type Preferences struct {
	NewCasePush *bool `json:"new_case_push"`
}

type Submission struct {
	DisplayName      string     `json:"display_name"`
	OrganizationName *string    `json:"organization_name"`
	Contact          Contact    `json:"verification_contact"`
	RegionID         value.ID   `json:"region_id"`
	AreaCenter       *geo.Point `json:"area_center"`
	RadiusM          int32      `json:"radius_m"`
	AnimalTypes      []string   `json:"animal_types"`
	Capabilities     []string   `json:"requested_capabilities"`
	Availability     string     `json:"availability"`
}

type Patch struct {
	AreaCenter   *geo.Point   `json:"area_center"`
	RadiusM      *int32       `json:"radius_m"`
	Availability *string      `json:"availability"`
	Preferences  *Preferences `json:"notification_preferences"`
}

type Onboarding struct {
	Intent       string     `json:"usage_intent"`
	RegionID     value.ID   `json:"region_id"`
	AreaCenter   *geo.Point `json:"area_center"`
	RadiusM      *int32     `json:"radius_m"`
	Availability *string    `json:"availability"`
}
