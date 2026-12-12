package app

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases"
	geoapi "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	accounts "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type coverage struct{ tx pgx.Tx }

func (c coverage) Region(ctx context.Context, point geoapi.Point, region value.ID) (value.ID, error) {
	id, err := geo.ResolveRegion(ctx, c.tx, geo.Point(point), pgtype.UUID(region))
	return value.ID(id), err
}

func (c coverage) PublicPoint(ctx context.Context, region value.ID, point geoapi.Point, sensitive bool) (*geoapi.Point, error) {
	result, err := geo.ProjectPublicPoint(ctx, c.tx, pgtype.UUID(region), geo.Point(point), sensitive)
	return (*geoapi.Point)(result), err
}

func caseDependencies(auth *identity.Service) cases.Dependencies {
	return cases.Dependencies{
		Account: func(tx pgx.Tx) accounts.ActiveAccount {
			return func(ctx context.Context, credentials accounts.Credentials) (value.ID, error) {
				id, err := auth.ActiveAccountInTx(ctx, credentials, sqlc.New(tx))
				if _, code, _ := identity.Problem(err); code == "AUTH_REQUIRED" {
					return value.ID{}, accounts.ErrRequired
				}
				return value.ID(id), err
			}
		},
		Coverage: func(tx pgx.Tx) geoapi.Coverage { return coverage{tx} },
	}
}
