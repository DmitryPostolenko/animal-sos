package postgres

import "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/moderationprojection"

func DeliveredMarkerContribution() moderationprojection.DeliveredUpdate {
	return moderationprojection.NewDeliveredUpdate(`UPDATE public.moderation_notices n SET delivered_at=clock_timestamp()
		FROM pending WHERE n.id=pending.id`)
}
