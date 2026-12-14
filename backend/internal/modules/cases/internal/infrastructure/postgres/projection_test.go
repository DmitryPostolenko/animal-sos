package postgres

import (
	"encoding/json"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestProjectionFields(t *testing.T) {
	assertFields := func(value any, want ...string) {
		t.Helper()
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(encoded, &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Fatalf("%T has %d fields, want %d", value, len(got), len(want))
		}
		for _, field := range want {
			if _, ok := got[field]; !ok {
				t.Errorf("%T missing field %s", value, field)
			}
		}
	}
	public := []string{"id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district"}
	assertFields(model.PublicCase{}, public...)
	assertFields(ProjectEligible(sqlc.ReadEligibleResponderCasesRow{}), append(public, "observations", "urgency", "version", "approximate_distance_m", "media_placeholders")...)
	assertFields(ProjectClosed(sqlc.ReadClosedAssigneeCasesRow{}), "id", "status", "closed_at", "outcome", "cancel_reason")
	row := sqlc.ReadCaseEventPageRow{
		EventOutcome: "handed_over", ActorLabel: pgtype.Text{String: "DEMO", Valid: true},
		ObservationID: pgtype.UUID{Valid: true}, PrivateNote: pgtype.Text{String: "DEMO", Valid: true},
	}
	participant := ProjectParticipantEvent(row)
	if participant.Outcome == nil || *participant.Outcome != row.EventOutcome || participant.ActorLabel == nil ||
		participant.Observation == nil || participant.Observation.PrivateNote == nil || *participant.Observation.PrivateNote != row.PrivateNote.String {
		t.Fatal("participant event lost authorized details")
	}
	assertFields(ProjectSafeEvent(row), "id", "type", "created_at")
}

func TestPointProjectionBytes(t *testing.T) {
	public := &geo.Point{Lat: 1, Lon: 2}
	exact := &model.Location{Point: geo.Point{Lat: 3, Lon: 4}, Source: "manual"}
	for _, test := range []struct {
		value           any
		point, location string
	}{
		{model.PublicCase{}, "null", ""},
		{model.PublicCase{ApproximatePoint: public}, `{"lat":1,"lon":2}`, ""},
		{model.ParticipantCase{ApproximatePoint: public, Location: exact}, `{"lat":1,"lon":2}`, `{"lat":3,"lon":4,"source":"manual","accuracy_m":null}`},
	} {
		data, err := json.Marshal(test.value)
		var fields map[string]json.RawMessage
		if err != nil || json.Unmarshal(data, &fields) != nil || string(fields["approximate_point"]) != test.point || string(fields["location"]) != test.location {
			t.Fatalf("unexpected public or private point projection: %T", test.value)
		}
	}
}
