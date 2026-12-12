package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) CheckCaseScope(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (bool, error) {
	row := s.tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM public.cases WHERE id=$1 AND ($2::boolean OR region_id=ANY($3::uuid[]))
	)`, pgtype.UUID(id), globalScope, dbtx.UUIDs(regions))
	var out bool
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}
