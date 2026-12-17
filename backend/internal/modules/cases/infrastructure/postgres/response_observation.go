package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s OutboxDelivery) ObserveCaseResponse(ctx context.Context, observation contract.ResponseObservation) error {
	p := sqlc.StoreResponseStateParams{
		CaseID: pgtype.UUID(observation.CaseID), DispatchGeneration: observation.DispatchGeneration, ResponseState: observation.State,
	}
	if observation.DueAt != nil {
		p.DueAt = pgtype.Timestamptz{Time: *observation.DueAt, Valid: true}
	}
	return s.q.StoreResponseState(ctx, p)
}
