package postgres

import "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasurebatch"

func SenderOutboxContribution() erasurebatch.SenderOutboxDeletion {
	return erasurebatch.NewSenderOutboxDeletion(`DELETE FROM public.outbox_jobs WHERE event_id IN (SELECT event_id FROM public.case_messages WHERE sender_id=$1)`)
}
