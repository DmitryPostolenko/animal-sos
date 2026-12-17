package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OutboxLeases struct{ q *sqlc.Queries }

func NewOutboxLeases(pool *pgxpool.Pool) OutboxLeases {
	return OutboxLeases{q: sqlc.New(pool)}
}

func (s OutboxLeases) ClaimCaseJobs(ctx context.Context, p contract.OutboxClaim) ([]contract.OutboxLease, error) {
	rows, err := s.q.ClaimNotificationJobs(ctx, sqlc.ClaimNotificationJobsParams{
		Kinds: p.Kinds, BatchSize: p.BatchSize, MaxAttempts: p.MaxAttempts, LeaseSeconds: p.LeaseSeconds,
	})
	if err != nil {
		return nil, err
	}
	out := make([]contract.OutboxLease, 0, len(rows))
	for _, row := range rows {
		out = append(out, contract.OutboxLease{ID: value.ID(row.ID), EventID: value.ID(row.EventID), LeaseToken: value.ID(row.LeaseToken), Attempts: row.Attempts})
	}
	return out, nil
}
