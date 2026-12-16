package postgres

import "testing"

func TestCaseOutboxContributionSuppliesSealedCaseDelete(t *testing.T) {
	got, err := CaseOutboxContribution().CaseOutboxSQL()
	if err != nil || got != "DELETE FROM public.outbox_jobs j USING public.case_events e WHERE e.id=j.event_id AND e.case_id=$1" {
		t.Fatalf("unexpected sealed outbox deletion: %q, %v", got, err)
	}
}
