package postgres

import "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasurebatch"

func CaseObservationContribution() erasurebatch.CaseObservationDeletion {
	return erasurebatch.NewCaseObservationDeletion(`DELETE FROM public.case_response_observations WHERE case_id=$1`)
}
