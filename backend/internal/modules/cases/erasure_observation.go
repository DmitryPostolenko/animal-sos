package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasurebatch"
)

// ErasureObservationDelete contributes Cases' exact slot to the erasure batch.
func ErasureObservationDelete() erasurebatch.CaseObservationDeletion {
	return postgres.CaseObservationContribution()
}
