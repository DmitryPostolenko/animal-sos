package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// RegionWrite is the state the transaction-bound adapter needs to persist.
type RegionWrite struct {
	ID                  value.ID
	Name                *string
	Geometry            *string
	Enabled             *bool
	Timezone            *string
	OperatorHours       *contract.Hours
	Locale              *string
	PublicGridM         *int
	ResponderRadiusMaxM *int
}

type RegionStore interface {
	ValidateGeometry(context.Context, string) (bool, error)
	CreateRegion(context.Context, RegionWrite) (contract.StaffRegion, error)
	UpdateRegion(context.Context, RegionWrite) (contract.StaffRegion, error)
}

// RegionChanges applies an authorized change without opening a transaction.
type RegionChanges struct{ Store RegionStore }

func (s RegionChanges) Save(ctx context.Context, change contract.RegionChange) (contract.StaffRegion, error) {
	var geometry *string
	if change.Polygon != nil {
		encoded, err := change.Polygon.GeoJSON()
		if err != nil {
			return contract.StaffRegion{}, contract.ErrInvalidRegionGeometry
		}
		valid, err := s.Store.ValidateGeometry(ctx, encoded)
		if err != nil {
			return contract.StaffRegion{}, err
		}
		if !valid {
			return contract.StaffRegion{}, contract.ErrInvalidRegionGeometry
		}
		geometry = &encoded
	}

	write := RegionWrite{
		ID: change.ID, Name: change.Name, Geometry: geometry,
		Enabled: change.Enabled, Timezone: change.Timezone, OperatorHours: change.OperatorHours,
		Locale: change.Locale, PublicGridM: change.PublicGridM, ResponderRadiusMaxM: change.ResponderRadiusMaxM,
	}
	if !write.ID.Valid {
		return s.Store.CreateRegion(ctx, write)
	}
	return s.Store.UpdateRegion(ctx, write)
}
