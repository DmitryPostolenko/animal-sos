package staff

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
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
