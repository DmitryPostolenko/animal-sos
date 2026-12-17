package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func (s Store) LockJobCase(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error) {
	return s.Cases().LockJobCase(ctx, caseID, globalScope, regions)
}
