package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s OutboxDelivery) ReadFencedCaseJob(ctx context.Context, p contract.CaseJobFence) (contract.CaseJobEvent, bool, error) {
	eventID := pgtype.UUID(p.EventID)
	// The case/region lock statement must finish before locking this job.
	if _, err := s.q.LockNotificationCase(ctx, eventID); err != nil {
		return contract.CaseJobEvent{}, false, fencedReadError(err)
	}
	row, err := s.q.ReadFencedNotification(ctx, sqlc.ReadFencedNotificationParams{
		ID: pgtype.UUID(p.JobID), EventID: eventID, LeaseToken: pgtype.UUID(p.LeaseToken),
	})
	if err != nil {
		return contract.CaseJobEvent{}, false, fencedReadError(err)
	}
	event := contract.CaseJobEvent{
		Kind: row.Kind, EventType: row.EventType, Urgency: row.Urgency, CaseID: value.ID(row.CaseID), SourceAt: row.SourceAt.Time,
		DispatchGeneration: row.DispatchGeneration, CurrentDispatch: row.CurrentDispatch,
		Evaluated: row.Evaluated, ResponseSignaled: row.ResponseSignaled,
	}
	if row.DueAt.Valid {
		event.DueAt = &row.DueAt.Time
	}
	return event, true, nil
}

func fencedReadError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}
