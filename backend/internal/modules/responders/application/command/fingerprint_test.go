package command

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func legacyPayloads() []struct {
	name string
	body any
} {
	region := value.ParseID("11111111-1111-4111-8111-111111111111")
	center := &geo.Point{Lat: -37.42, Lon: -144.013}
	return []struct {
		name string
		body any
	}{
		{"apply-full", Submission{DisplayName: "DEMO <volunteer>\u2028", OrganizationName: new(""), Contact: application.Contact{Type: "email", Value: "demo@example.invalid"}, RegionID: region, AreaCenter: center, RadiusM: 2000, AnimalTypes: []string{"bird", "dog"}, Capabilities: []string{"basic_assistance", "wildlife_handling"}, Availability: "available"}},
		{"apply-nil-and-empty", Submission{DisplayName: "DEMO", AnimalTypes: nil, Capabilities: []string{}}},
		{"apply-empty-and-nil", Submission{DisplayName: "DEMO", AnimalTypes: []string{}, Capabilities: nil}},
		{"patch-full", Patch{AreaCenter: center, RadiusM: new(int32(3000)), Availability: new("paused"), Preferences: &application.Preferences{NewCasePush: new(false)}}},
		{"patch-optional", Patch{Availability: new("available")}},
		{"patch-nested-null", Patch{Preferences: &application.Preferences{}}},
		{"onboard-full", Onboarding{Intent: "both", RegionID: region, AreaCenter: center, RadiusM: new(int32(1000)), Availability: new("available")}},
		{"onboard-optional", Onboarding{Intent: "request_help"}},
	}
}

// Captured with the original json.Marshal(payload) and Profiles.digest on
// 3915764, using only synthetic inputs and a test key.
func TestLegacyProfileFingerprints(t *testing.T) {
	data, err := os.ReadFile("testdata/v1-fingerprints.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden []struct{ Name, JSON, HMAC string }
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	payloads := legacyPayloads()
	if len(payloads) != len(golden) {
		t.Fatal("legacy fingerprint fixture set changed")
	}
	c := identity.Credentials{}
	for i, fixture := range golden {
		t.Run(fixture.Name, func(t *testing.T) {
			spec := payloads[i]
			if spec.name != fixture.Name {
				t.Fatal("legacy fingerprint fixture order changed")
			}
			input, ok := spec.body.(interface{ fingerprintJSON() ([]byte, error) })
			if !ok {
				t.Fatal("fixture is not a responder command")
			}
			body, err := input.fingerprintJSON()
			if err != nil || string(body) != fixture.JSON {
				t.Fatalf("legacy payload encoding changed: %s (%v)", body, err)
			}
			oldDigest, err := hex.DecodeString(fixture.HMAC)
			if err != nil {
				t.Fatal(err)
			}
			store := &profiles{body: oldDigest}
			service := store.service()
			service.Key[0] = 0x42
			if got := hex.EncodeToString(service.digest("command", body)); got != fixture.HMAC {
				t.Fatal("stored command digest changed")
			}
			const key = "DEMO-responder-legacy-replay"
			switch in := spec.body.(type) {
			case Submission:
				_, err = service.Apply(t.Context(), c, key, in)
			case Patch:
				_, err = service.Patch(t.Context(), c, key, in)
			case Onboarding:
				_, err = service.Onboard(t.Context(), c, key, in)
			}
			if err != nil || store.calls != "read " {
				t.Fatalf("legacy receipt did not replay without writing: %q, %v", store.calls, err)
			}
		})
	}
}
