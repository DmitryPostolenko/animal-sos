package application

import (
	"context"

	erasure "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func readDeletionPage(ctx context.Context, tx DeletionStore, scope directoryScope, filters directoryFilters, after value.ID, limit int) ([]erasure.Status, error) {
	return tx.Requests().DeletionPage(ctx, erasure.StaffDeletionPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    filters.RegionID,
		Status:      filters.Status,
		After:       after,
		Limit:       limit,
	})
}

func (s Deletion) ListDeletions(ctx context.Context, c Credentials, query string) (directoryPage[erasure.Status], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "deletion")
	if err != nil {
		return directoryPage[erasure.Status]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "deletion", cursor, readDeletionPage, limit, func(v erasure.Status) value.ID { return v.ID })
}
