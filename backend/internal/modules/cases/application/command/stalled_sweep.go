package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StalledCase struct {
	ID        value.ID
	UpdatedAt time.Time
	Urgency   string
}

type StalledSweepStore interface {
	contract.OperatorSignalWriter
	LockStalledCases(context.Context, contract.StalledSweep) ([]StalledCase, error)
}

func SweepStalledCases(ctx context.Context, s StalledSweepStore, p contract.StalledSweep) error {
	rows, err := s.LockStalledCases(ctx, p)
	if err != nil {
		return err
	}
	for _, row := range rows {
		window := p.StandardWindow
		if row.Urgency == "urgent" {
			window = p.UrgentWindow
		}
		if err := s.Signal(ctx, row.ID, "stalled", row.UpdatedAt.Add(window)); err != nil {
			return err
		}
	}
	return nil
}
