package cases

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
)

func StaffVisibility(tx pgx.Tx, policy contract.VisibilityPolicy, coverage func(pgx.Tx) geo.Coverage) contract.CaseVisibility {
	return command.Visibility{
		Store: postgres.BindVisibility(tx), Policy: policy, Revoker: Revocations(tx),
		PublicPoint: func(ctx context.Context, region value.ID, exact geo.Point) (*geo.Point, error) {
			return coverage(tx).PublicPoint(ctx, region, exact, false)
		},
	}
}
