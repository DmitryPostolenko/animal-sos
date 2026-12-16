package postgres

import "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasurebatch"

func CaseOutboxContribution() erasurebatch.CaseOutboxDeletion {
	return erasurebatch.NewCaseOutboxDeletion(`DELETE FROM public.outbox_jobs j USING public.case_events e WHERE e.id=j.event_id AND e.case_id=$1`)
}
