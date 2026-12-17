package postgres

import "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasuretracking"

func ErasureCleanupContribution() erasuretracking.CleanupUpdate {
	return erasuretracking.NewCleanupUpdate(`UPDATE public.media_object_cleanup o SET delete_after=least(o.delete_after,clock_timestamp())
        FROM tracked WHERE o.object_key=tracked.object_key`)
}
