package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasurebatch"
)

// ErasureOutboxDelete contributes Cases' exact slot to the erasure batch.
func ErasureOutboxDelete() erasurebatch.CaseOutboxDeletion {
	return postgres.CaseOutboxContribution()
}
