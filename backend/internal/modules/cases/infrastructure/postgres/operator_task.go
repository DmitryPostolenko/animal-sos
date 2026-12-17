package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type OperatorTaskResolution struct{ tx pgx.Tx }

func BindOperatorTaskResolution(tx pgx.Tx) OperatorTaskResolution {
	return OperatorTaskResolution{tx: tx}
}

func (s OperatorTaskResolution) ResolveOperatorTask(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, "UPDATE public.operator_tasks SET resolved_at=clock_timestamp() WHERE id=$1", pgtype.UUID(id))
	return err
}
