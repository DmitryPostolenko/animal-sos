package command

import (
	"encoding/json"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application/command/fingerprint"
)

func (in Submission) fingerprintJSON() ([]byte, error) {
	return json.Marshal(fingerprint.Submission{
		DisplayName: in.DisplayName, OrganizationName: in.OrganizationName,
		Contact: fingerprint.Contact(in.Contact), RegionID: in.RegionID,
		AreaCenter: in.AreaCenter, RadiusM: in.RadiusM, AnimalTypes: in.AnimalTypes,
		Capabilities: in.Capabilities, Availability: in.Availability,
	})
}

func (in Patch) fingerprintJSON() ([]byte, error) {
	return json.Marshal(fingerprint.Patch{
		AreaCenter: in.AreaCenter, RadiusM: in.RadiusM, Availability: in.Availability,
		Preferences: (*fingerprint.Preferences)(in.Preferences),
	})
}

func (in Onboarding) fingerprintJSON() ([]byte, error) {
	return json.Marshal(fingerprint.Onboarding(in))
}
