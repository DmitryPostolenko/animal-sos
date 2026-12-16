package moderation

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/moderationprojection"
)

// ProjectionDeliveredMarker supplies Moderation's fixed marker leg to Delivery.
func ProjectionDeliveredMarker() moderationprojection.DeliveredUpdate {
	return postgres.DeliveredMarkerContribution()
}
