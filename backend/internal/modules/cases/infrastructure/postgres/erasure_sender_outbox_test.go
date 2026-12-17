package postgres

import "testing"

func TestSenderOutboxContributionSuppliesSealedSenderDelete(t *testing.T) {
	got, err := SenderOutboxContribution().SenderOutboxSQL()
	if err != nil || got != "DELETE FROM public.outbox_jobs WHERE event_id IN (SELECT event_id FROM public.case_messages WHERE sender_id=$1)" {
		t.Fatalf("unexpected sealed sender outbox deletion: %q, %v", got, err)
	}
}
