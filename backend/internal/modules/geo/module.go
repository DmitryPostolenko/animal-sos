// Package geo composes the geo operations independently of their storage.
package geo

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/infrastructure/cursor"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/transport/http"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
)

type Module struct{ handler transport.Handler }

// A region directory reader may be replaced without changing live coverage,
// contact eligibility or the shared geocoding quota.
type Dependencies struct {
	Regions  query.RegionReader
	Contacts query.ContactReader
	Spatial  query.SpatialReader
	Bounds   command.BoundsReader
	Quota    command.GeocodingQuota
	Account  identity.ActiveAccount
	Geocoder contract.Geocoder
}

func New(deps Dependencies, key [32]byte) *Module {
	coverage := query.Coverage{Reader: deps.Spatial}
	return &Module{handler: transport.Handler{
		Account: deps.Account, Region: coverage.Region,
		Geocoding: command.Geocoding{
			Bounds: deps.Bounds, Quota: deps.Quota, Region: coverage.Region,
			Provider: deps.Geocoder, Timeout: 1500 * time.Millisecond,
		},
		Directory: query.Directory{
			RegionReader: deps.Regions, ContactReader: deps.Contacts, Cursor: cursor.Codec{Key: key},
		},
	}}
}
