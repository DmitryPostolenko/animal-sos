package contract

import (
	"encoding/json"
	"testing"
	"time"
)

func staffFields(t *testing.T, projection any) map[string]json.RawMessage {
	t.Helper()
	data, err := json.Marshal(projection)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func TestStaffCompletedCaseRedactedShape(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 123456000, time.UTC)
	outcome := "handed_over"
	fields := staffFields(t, StaffCaseDetail{
		Status: "completed", ResponseState: "closed", ClosedAt: &at, Outcome: &outcome,
		Observations: []string{}, Media: []StaffMediaState{}, ReviewRequests: []StaffReviewRequest{},
	})
	for _, key := range []string{"reporter_id", "outcome_note", "description", "private_landmark", "location", "location_updated_at",
		"assignment", "approximate_point", "district", "related_case_id", "duplicate_of_case_id", "cancel_reason"} {
		if string(fields[key]) != "null" {
			t.Errorf("%s must remain present as null", key)
		}
	}
	for _, key := range []string{"observations", "media", "review_requests"} {
		if string(fields[key]) != "[]" {
			t.Errorf("%s must be an empty array", key)
		}
	}
	if len(fields) != 31 || string(fields["reporter_is_nearby"]) != "false" || string(fields["outcome"]) != `"handed_over"` ||
		string(fields["closed_at"]) != `"2026-01-01T12:00:00.123456Z"` {
		t.Fatal("unexpected redacted case projection")
	}
}

func TestStaffNestedFields(t *testing.T) {
	for _, test := range []struct {
		projection any
		count      int
		nullable   []string
	}{
		{StaffCaseAssignment{}, 5, []string{"organization_id", "responder_display_name"}},
		{StaffLocation{}, 4, []string{"accuracy_m"}},
		{StaffReviewRequest{}, 5, []string{"note"}},
		{StaffMediaState{}, 4, nil},
		{StaffHistoryEntry{}, 6, []string{"actor_label", "outcome", "observation"}},
		{StaffEventObservation{}, 3, []string{"private_note"}},
	} {
		fields := staffFields(t, test.projection)
		if len(fields) != test.count {
			t.Errorf("unexpected fields for %T", test.projection)
		}
		for _, key := range test.nullable {
			if string(fields[key]) != "null" {
				t.Errorf("%T requires %s even when null", test.projection, key)
			}
		}
	}
}
