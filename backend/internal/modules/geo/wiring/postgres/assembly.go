// Package postgres binds the geo module to the application's PostgreSQL
// pool and to transactions owned by collaborating commands.
package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	adapter "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/infrastructure/postgres/staff"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(pool *pgxpool.Pool, account identity.ActiveAccount, key [32]byte, provider contract.Geocoder) *geo.Module {
	store := adapter.New(pool)
	return geo.New(geo.Dependencies{
		Regions: store, Contacts: store, Spatial: store, Bounds: store, Quota: store,
		Account: account, Geocoder: provider,
	}, key)
}

func Spatial(pool *pgxpool.Pool) contract.Spatial {
	return query.Coverage{Reader: adapter.New(pool)}
}

func Bind(tx pgx.Tx) contract.Coverage { return query.Coverage{Reader: adapter.New(tx)} }

func AreaCheck(tx pgx.Tx) contract.AreaCheck {
	return query.Coverage{Reader: adapter.New(tx)}.ValidArea
}

type staffDirectory struct {
	staff.Store
	regions  command.RegionChanges
	contacts command.ContactChanges
}

func (s staffDirectory) SaveRegion(ctx context.Context, change contract.RegionChange) (contract.StaffRegion, error) {
	return s.regions.Save(ctx, change)
}

func (s staffDirectory) SaveContact(ctx context.Context, current contract.ContactRecord, change contract.ContactChange) (contract.ContactRecord, error) {
	return s.contacts.Save(ctx, current, change)
}

func StaffGeo(tx pgx.Tx) contract.Directory {
	store := staff.Bind(tx)
	return staffDirectory{Store: store, regions: command.RegionChanges{Store: store}, contacts: command.ContactChanges{Store: store}}
}

func Regions(pool *pgxpool.Pool) contract.EnabledRegions { return adapter.New(pool) }

func Retention(pool *pgxpool.Pool) func(context.Context) error { return adapter.Retention(pool) }
