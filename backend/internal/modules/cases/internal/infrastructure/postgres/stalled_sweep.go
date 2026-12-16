package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func (s OutboxDelivery) SweepStalledCases(ctx context.Context, p contract.StalledSweep) error {
	return command.SweepStalledCases(ctx, s, p)
}

func (s OutboxDelivery) LockStalledCases(ctx context.Context, p contract.StalledSweep) ([]command.StalledCase, error) {
	rows, err := s.q.LockStalledCases(ctx, sqlc.LockStalledCasesParams{
		UrgentMs: p.UrgentWindow.Milliseconds(), StandardMs: p.StandardWindow.Milliseconds(), BatchSize: p.Limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]command.StalledCase, 0, len(rows))
	for _, row := range rows {
		out = append(out, command.StalledCase{ID: value.ID(row.ID), UpdatedAt: row.UpdatedAt.Time, Urgency: row.Urgency})
	}
	return out, nil
}
