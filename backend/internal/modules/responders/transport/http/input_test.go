package transport

import (
	"testing"
)

func TestProfileFields(t *testing.T) {
	for _, raw := range []string{
		`{"notification_preferences":{"new_case_push":true,"new_case_push":false}}`,
		`{"notification_preferences":{"New_Case_Push":true}}`,
		`{"notification_preferences":{"new_case_push":null}}`,
		`{"notification_preferences":{"new_case_push":true,"ordinary_access":true}}`,
		`{"availability":"available","availability":"paused"}`,
	} {
		if _, ok := readPatch([]byte(raw)); ok {
			t.Error("ambiguous or unexpected fields accepted")
		}
	}
	if _, ok := readPatch([]byte(`{"notification_preferences":{"new_case_push":false}}`)); !ok {
		t.Error("explicit opt-out denied")
	}
	if _, ok := readPilotOnboarding([]byte(`{"usage_intent":"offer_help","region_id":"not-a-region"}`)); ok {
		t.Fatal("malformed region treated as omitted")
	}
}

func TestAreaCenterInput(t *testing.T) {
	const area = `,"radius_m":1000,"availability":"available","region_id":"11111111-1111-4111-8111-111111111111"`
	const application = `{"display_name":"DEMO","verification_contact":{"type":"email","value":"demo@example.invalid"},"animal_types":["dog"],"requested_capabilities":["transport"],"area_center":`
	for _, point := range []string{
		`{"lon":-180,"lat":90}`,
		`null`, `{}`, `{"lon":0}`, `{"lat":1,"LON":0}`, `{"lat":0,"lon":1,"other":true}`,
		`{"lat":0,"lat":1,"lon":2}`, `{"lat":1,"lon":null}`, `{"lat":91,"lon":2}`,
	} {
		want := point == `{"lon":-180,"lat":90}`
		_, apply := readApplication([]byte(application + point + area + "}"))
		_, onboard := readPilotOnboarding([]byte(`{"usage_intent":"both","area_center":` + point + area + "}"))
		patch, edit := readPatch([]byte(`{"area_center":` + point + `,"radius_m":1000}`))
		if apply != want || onboard != want || edit != want {
			t.Fatalf("area center acceptance: apply=%v, onboard=%v, patch=%v; want %v", apply, onboard, edit, want)
		}
		if want {
			if patch.AreaCenter == nil || patch.AreaCenter.Lat != 90 || patch.AreaCenter.Lon != -180 ||
				patch.RadiusM == nil || *patch.RadiusM != 1000 || patch.Availability != nil || patch.Preferences != nil {
				t.Fatal("normalized responder patch changed")
			}
		}
	}
}
