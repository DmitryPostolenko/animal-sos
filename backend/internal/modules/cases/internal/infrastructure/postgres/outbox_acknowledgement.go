package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type OutboxAcknowledgement struct{ q *sqlc.Queries }

func BindOutboxAcknowledgement(tx pgx.Tx) OutboxAcknowledgement {
	return OutboxAcknowledgement{q: sqlc.New(tx)}
}

func (s OutboxAcknowledgement) AcknowledgeCaseJob(ctx context.Context, p contract.OutboxAcknowledgement) (bool, error) {
	n, err := s.q.FinishNotificationJob(ctx, sqlc.FinishNotificationJobParams{
		ID: pgtype.UUID(p.JobID), LeaseToken: pgtype.UUID(p.LeaseToken), Outcome: string(p.Outcome),
	})
	return n > 0, err
}
