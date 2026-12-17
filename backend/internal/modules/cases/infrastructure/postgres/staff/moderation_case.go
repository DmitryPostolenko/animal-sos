package staff

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Assignment(ctx context.Context, id value.ID) (value.ID, error) {
	a, err := sqlc.New(s.tx).ReadActiveCaseAssignment(ctx, pgtype.UUID(id))
	return value.ID(a.ID), dbtx.Result(err)
}

func (s Store) Clock(ctx context.Context) (time.Time, error) {
	at, err := sqlc.New(s.tx).CasePublicationClock(ctx)
	return at.Time, err
}

func (s Store) Handoff(ctx context.Context, id value.ID) error {
	return sqlc.New(s.tx).QueueAssignmentHandoff(ctx, pgtype.UUID(id))
}

func (s Store) LockSuspensionCases(ctx context.Context, target value.ID) ([]contract.SuspensionCase, error) {
	rows, err := s.tx.Query(ctx, `SELECT c.id,c.region_id,c.version FROM public.cases c
		WHERE c.closed_at IS NULL AND (c.author_id=$1 OR EXISTS (
			SELECT 1 FROM public.case_assignments a WHERE a.case_id=c.id AND a.ended_at IS NULL AND a.responder_id=$1))
		ORDER BY c.id FOR UPDATE OF c`, pgtype.UUID(target))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (contract.SuspensionCase, error) {
		var out contract.SuspensionCase
		err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.RegionID), &out.Version)
		return out, err
	})
}
