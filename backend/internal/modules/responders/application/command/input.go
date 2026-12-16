package command

import (
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Submission struct {
	DisplayName      string
	OrganizationName *string
	Contact          application.Contact
	RegionID         value.ID
	AreaCenter       *geo.Point
	RadiusM          int32
	AnimalTypes      []string
	Capabilities     []string
	Availability     string
}

type Patch struct {
	AreaCenter   *geo.Point
	RadiusM      *int32
	Availability *string
	Preferences  *application.Preferences
}

type Onboarding struct {
	Intent       string
	RegionID     value.ID
	AreaCenter   *geo.Point
	RadiusM      *int32
	Availability *string
}
