package media

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasuretracking"
)

// ErasureCleanupTracking contributes Media's exact leg to the Erasure adapter.
func ErasureCleanupTracking() erasuretracking.CleanupUpdate {
	return postgres.ErasureCleanupContribution()
}
