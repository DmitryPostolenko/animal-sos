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
