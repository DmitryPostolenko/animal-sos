package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

// RegionStore checks topology before persisting a supplied boundary in the
// caller's transaction. An omitted polygon leaves an existing boundary intact.
type RegionStore interface {
	CreateRegion(context.Context, contract.RegionChange) (contract.StaffRegion, error)
	UpdateRegion(context.Context, contract.RegionChange) (contract.StaffRegion, error)
}

// RegionChanges applies an authorized change without opening a transaction.
type RegionChanges struct{ Store RegionStore }

func (s RegionChanges) Save(ctx context.Context, change contract.RegionChange) (contract.StaffRegion, error) {
	if change.Polygon != nil && !change.Polygon.ValidShape() {
		return contract.StaffRegion{}, contract.ErrInvalidRegionGeometry
	}
	if !change.ID.Valid {
		return s.Store.CreateRegion(ctx, change)
	}
	return s.Store.UpdateRegion(ctx, change)
}
