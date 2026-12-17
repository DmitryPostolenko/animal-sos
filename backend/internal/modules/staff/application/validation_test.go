package application

import (
	"strings"
	"testing"
)

func TestStaffContactInputs(t *testing.T) {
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
