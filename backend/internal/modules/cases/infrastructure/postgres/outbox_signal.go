package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

// Signal executes the single Rescue/Delivery statement on the bound transaction.
func (s OutboxDelivery) Signal(ctx context.Context, id value.ID, kind string, due time.Time) error {
	return s.q.RecordOperatorSignal(ctx, sqlc.RecordOperatorSignalParams{CaseID: pgtype.UUID(id), Kind: kind, DueAt: pgtype.Timestamptz{Time: due, Valid: true}})
}
