package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasurebatch"
)

// ErasureSenderOutboxDelete contributes Cases' exact sender slot to the account erasure batch.
func ErasureSenderOutboxDelete() erasurebatch.SenderOutboxDeletion {
	return postgres.SenderOutboxContribution()
}
