package command

import (
	"crypto/sha256"
	"encoding/hex"

	"testing"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// These fixtures preserve the original #159 bytes before the versioned digest.
func TestCaseReceiptBytesV1(t *testing.T) {
	id := value.ParseID("11111111-1111-4111-8111-111111111111")
	draft := value.ParseID("22222222-2222-4222-8222-222222222222")
	at := time.Date(2026, 1, 3, 4, 5, 6, 123456000, time.UTC)
	point := Location{Point: geo.Point{Lat: 1, Lon: 2}, Source: "manual"}
	publish := Create{ClientRequestID: draft, AnimalType: "cat", Situation: "injured", Observations: []string{"visible_injury"}, ObservedAt: at,
		Location: point, PrivateLandmark: new("DEMO"), ReporterIsNearby: true, UGCRulesVersion: "demo-v1"}
	patch := Patch{Observations: new([]string{}), Location: &point, PrivateLandmark: &PatchText{}, Description: &PatchText{Value: new("Synthetic")}, ContactSharing: &ContactPatch{}}
	observation := Observation{Observations: []string{"near_traffic"}, ObservedAt: at}
	assignment := AssignmentInput{CaseID: id, Version: 3, Reason: "Synthetic"}
	for _, tc := range []struct {
		name    string
		produce func() ([]byte, error)
		want    string
	}{
		{"publish", func() ([]byte, error) { return publicationBytes(publish) }, "31f4a4c4ebd308e7c960e011931390a5576e28fbf90c1621177675e13eee0a2b"},
		{"patch", func() ([]byte, error) { return editBytes(id, 3, patch) }, "96683b0a7e46b461e02977dedb6e6c0e9e7a6f83eb5f7fb4dce383431b982fbf"},
		{"follow", func() ([]byte, error) { return followBytes(id, nil) }, "1647f3a8359468f99d3d36f1c55459f74a6d28a12d74f4788791dd0254f67618"},
		{"observation", func() ([]byte, error) { return followBytes(id, &observation) }, "58f2be46e7a5ae1e1449f630f21d5c9253f3c3c3d1216bf1521042985f5e160a"},
		{"assignment", func() ([]byte, error) { return assignmentBytes(assignment) }, "b3e1ff4dbce065f3c6f9e6cf901bfab77e69d07f8360179d4480e42638182874"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, err := tc.produce()
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(payload)
			got := hex.EncodeToString(sum[:])
			if got != tc.want {
				t.Fatal("v1 receipt encoding changed")
			}
		})
	}
}
