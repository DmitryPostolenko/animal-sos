package transport

import (
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type contact struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type preferences struct {
	NewCasePush *bool `json:"new_case_push"`
}

type proposal struct {
	ID      value.ID  `json:"id"`
	Center  geo.Point `json:"area_center"`
	RadiusM int32     `json:"radius_m"`
}

type profileResponse struct {
	ID                    value.ID    `json:"id"`
	OrdinaryAccess        bool        `json:"ordinary_access,omitempty"`
	VerificationStatus    string      `json:"verification_status"`
	DisplayName           *string     `json:"display_name"`
	OrganizationName      *string     `json:"organization_name"`
	Contact               *contact    `json:"verification_contact"`
	RegionID              value.ID    `json:"region_id"`
	AreaCenter            *geo.Point  `json:"area_center"`
	RadiusM               *int32      `json:"radius_m"`
	AnimalTypes           []string    `json:"animal_types"`
	RequestedCapabilities []string    `json:"requested_capabilities"`
	ApprovedCapabilities  []string    `json:"approved_capabilities"`
	Availability          string      `json:"availability"`
	Preferences           preferences `json:"notification_preferences"`
	RequestedArea         *proposal   `json:"requested_area"`
}

type profileApplication struct {
	DisplayName      string     `json:"display_name"`
	OrganizationName *string    `json:"organization_name"`
	Contact          contact    `json:"verification_contact"`
	RegionID         value.ID   `json:"region_id"`
	AreaCenter       *geo.Point `json:"area_center"`
	RadiusM          int32      `json:"radius_m"`
	AnimalTypes      []string   `json:"animal_types"`
	Capabilities     []string   `json:"requested_capabilities"`
	Availability     string     `json:"availability"`
}

type profilePatch struct {
	AreaCenter   *geo.Point   `json:"area_center"`
	RadiusM      *int32       `json:"radius_m"`
	Availability *string      `json:"availability"`
	Preferences  *preferences `json:"notification_preferences"`
}

type pilotOnboarding struct {
	Intent       string     `json:"usage_intent"`
	RegionID     value.ID   `json:"region_id"`
	AreaCenter   *geo.Point `json:"area_center"`
	RadiusM      *int32     `json:"radius_m"`
	Availability *string    `json:"availability"`
}

func (s profileApplication) input() command.Submission {
	return command.Submission{
		DisplayName: s.DisplayName, OrganizationName: s.OrganizationName,
		Contact: application.Contact(s.Contact), RegionID: s.RegionID,
		AreaCenter: s.AreaCenter, RadiusM: s.RadiusM, AnimalTypes: s.AnimalTypes,
		Capabilities: s.Capabilities, Availability: s.Availability,
	}
}

func (p profilePatch) input() command.Patch {
	return command.Patch{
		AreaCenter: p.AreaCenter, RadiusM: p.RadiusM, Availability: p.Availability,
		Preferences: (*application.Preferences)(p.Preferences),
	}
}

func response(p application.Profile) profileResponse {
	return profileResponse{
		ID: p.ID, OrdinaryAccess: p.OrdinaryAccess, VerificationStatus: p.VerificationStatus,
		DisplayName: p.DisplayName, OrganizationName: p.OrganizationName, Contact: (*contact)(p.Contact),
		RegionID: p.RegionID, AreaCenter: p.AreaCenter, RadiusM: p.RadiusM, AnimalTypes: p.AnimalTypes,
		RequestedCapabilities: p.RequestedCapabilities, ApprovedCapabilities: p.ApprovedCapabilities,
		Availability: p.Availability, Preferences: preferences(p.Preferences), RequestedArea: (*proposal)(p.RequestedArea),
	}
}
