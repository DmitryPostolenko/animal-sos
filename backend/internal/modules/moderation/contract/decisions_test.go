package contract

import "testing"

func TestModerationDecisions(t *testing.T) {
	for _, action := range []string{"restore", "hide", "invalid"} {
		if _, ok := MessageState("removed", action); ok {
			t.Errorf("removed message accepted %s", action)
		}
	}
	if visibility, state, ok := CaseVisibility("hidden", "suspected_cruelty", "restore"); !ok || visibility != "restricted" || state != "normal" {
		t.Fatal("restoring a sensitive case must not make it public")
	}
	if _, _, ok := CaseVisibility("hidden", "", "invalid"); ok {
		t.Fatal("unknown case action relisted a case")
	}
	ready := StaffMediaState{Processing: "ready", Sensitivity: "prohibited"}
	if ready.Allows("allowed_restricted", "non_graphic") || ready.Allows("allowed_restricted", "prohibited") || !ready.Allows("blocked", "prohibited") {
		t.Fatal("prohibited material may only remain blocked")
	}
	if (StaffMediaState{Processing: "pending"}).Allows("allowed_restricted", "non_graphic") {
		t.Fatal("unprocessed media was released")
	}
	if ValidReply("pending_review", "reports.review_complete") || !ValidReply("dismissed", "reports.dismissed") {
		t.Fatal("reply did not match decision")
	}
}
