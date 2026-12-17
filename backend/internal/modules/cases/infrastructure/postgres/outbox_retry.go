package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s OutboxLeases) RetryCaseJob(ctx context.Context, p contract.OutboxRetry) error {
	return s.q.RetryNotificationJob(ctx, sqlc.RetryNotificationJobParams{
		ID: pgtype.UUID(p.JobID), LeaseToken: pgtype.UUID(p.LeaseToken), MaxAttempts: p.MaxAttempts, DelayMs: p.DelayMillis,
	})
}
