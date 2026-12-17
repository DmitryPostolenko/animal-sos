package command

import "testing"

func TestStaffAndReporterRules(t *testing.T) {
	r := Rules{}
	if !r.ValidStaffCancellation("policy_violation") || ReporterCancellation("policy_violation") || !ReporterCancellation("withdrawn") {
		t.Fatal("cancellation authority changed")
	}
	if !r.ValidMilestone("departed") || r.ValidMilestone("finished") || !r.ValidOutcome("handed_over") || r.ValidOutcome("departed") {
		t.Fatal("a milestone cannot substitute for an outcome")
	}
}
