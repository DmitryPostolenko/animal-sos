package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) LockJobCase(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `SELECT c.region_id FROM public.cases c
			JOIN public.service_regions r ON r.id=c.region_id
			WHERE c.id=$1 AND ($2::boolean OR c.region_id=ANY($3::uuid[])) FOR SHARE OF c,r`, pgtype.UUID(caseID), globalScope, dbtx.UUIDs(regions))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}
