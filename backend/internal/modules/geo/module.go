package geo

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/internal/infrastructure/cursor"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/internal/infrastructure/postgres"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/internal/transport/http"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct{ handler transport.Handler }

func New(pool *pgxpool.Pool, account identity.ActiveAccount, key [32]byte, provider contract.Geocoder) *Module {
	store := postgres.New(pool)
	coverage := query.Coverage{Reader: store}
	return &Module{handler: transport.Handler{
		Account: account, Region: coverage.Region,
		Location:  query.Locations{Reader: store, Coverage: coverage, Provider: provider, Timeout: 1500 * time.Millisecond},
		Directory: query.Directory{Reader: store, Cursor: cursor.Codec{Key: key}},
	}}
}

func Spatial(pool *pgxpool.Pool) contract.Spatial {
	return query.Coverage{Reader: postgres.New(pool)}
}

func boundSpatial(db pgx.Tx) contract.Spatial {
	return query.Coverage{Reader: postgres.New(db)}
}

func Bind(tx pgx.Tx) contract.Coverage { return boundSpatial(tx) }

func AreaCheck(tx pgx.Tx) contract.AreaCheck { return boundSpatial(tx).ValidArea }

func Regions(db *pgxpool.Pool) contract.EnabledRegions { return postgres.New(db) }

func Retention(pool *pgxpool.Pool) func(context.Context) error { return postgres.Retention(pool) }
