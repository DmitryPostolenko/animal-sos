package transport

import (
	"encoding/json"
	"testing"
)

func TestContactInputWire(t *testing.T) {
	var cmd contactCommand
	if err := json.Unmarshal([]byte(`{"url":null,"name":"Clinic","verified_at":"2026-02-01T00:00:00.123456789Z"}`), &cmd); err != nil {
		t.Fatal(err)
	}
	if cmd.Phone.Present || !cmd.URL.Present || cmd.URL.Value != nil || cmd.Name.Value == nil || *cmd.Name.Value != "Clinic" {
		t.Fatal("absent input and explicit removal were conflated")
	}
	if cmd.VerifiedAt == nil || cmd.VerifiedAt.Nanosecond() != 123456000 {
		t.Fatal("database precision not preserved")
	}
	for _, raw := range []string{`{"expires_at":"2026-02-01T01:00:00+01:00"}`, `{"verified_at":"2026-02-01T00:00:00,3Z"}`, `{"url":42}`} {
		if json.Unmarshal([]byte(raw), &cmd) == nil {
			t.Fatal("invalid contact input accepted")
		}
	}
}
