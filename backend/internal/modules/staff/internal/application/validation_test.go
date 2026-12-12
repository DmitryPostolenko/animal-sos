package application

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStaffContactInputs(t *testing.T) {
	var cmd ContactCommand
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
	if !ValidContactCapabilities([]string{"transport", "veterinary_care"}) || ValidContactCapabilities([]string{"transport", "transport"}) || ValidContactCapabilities([]string{"invalid"}) {
		t.Fatal("capability checks failed")
	}
	if !ValidContactURL("https://example.test/help") {
		t.Fatal("valid link rejected")
	}
	for _, bad := range []string{"http://example.test", "https://example.test/?q=1", "https://user@example.test/", "https://"} {
		if ValidContactURL(bad) {
			t.Fatal("unsafe contact link")
		}
	}
}

func TestStaffAuditFilters(t *testing.T) {
	id := testID(4)
	f, limit, cursor, ok := ParseAuditQuery("target_id=" + id.String() + "&target_type=case&action=read_private&limit=2&cursor=x")
	if !ok || f.TargetID != id || f.Action != "read_private" || f.TargetType != "case" || limit != 2 || cursor != "x" {
		t.Fatal("filter lost")
	}
	for _, q := range []string{"limit=101", "region_id=?", "actor_id=", "action=invalid", "target_type=invalid", "limit=1&limit=2", "unknown=x"} {
		if _, _, _, ok := ParseAuditQuery(q); ok {
			t.Errorf("accepted %s", q)
		}
	}
}

func TestRecoveryLength(t *testing.T) {
	for _, n := range []int{15, 16, 64, 65} {
		if ValidRecovery(strings.Repeat("x", n)) != (n >= 16 && n <= 64) {
			t.Fatal("unexpected recovery code length", n)
		}
	}
}
