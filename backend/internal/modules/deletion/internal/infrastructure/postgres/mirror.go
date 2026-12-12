package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Pending(ctx context.Context, limit int) ([]domain.Record, error) {
	rows, err := pendingEntries(ctx, s.tx, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Record, error) {
		item := domain.Record{Version: domain.Version}
		err := row.Scan((*pgtype.UUID)(&item.ID), &item.Kind, (*pgtype.UUID)(&item.Target), (*pgtype.UUID)(&item.Job), &item.At)
		item.At = item.At.UTC()
		return item, err
	})
}

func (s Store) Acknowledge(ctx context.Context, id value.ID) error {
	_, err := markMirrored(ctx, s.tx, pgtype.UUID(id))
	return err
}

func (s Store) Lock(ctx context.Context) error { _, err := lockJournal(ctx, s.tx); return err }
func (s Store) Time(ctx context.Context) (time.Time, error) {
	var at time.Time
	err := journalTime(ctx, s.tx).Scan(&at)
	return at, err
}

func (s Store) MissingJob(ctx context.Context) (bool, error) {
	var missing bool
	err := verifyJobs(ctx, s.tx).Scan(&missing)
	return missing, err
}

func (s Store) Entries(ctx context.Context) ([]application.Entry, error) {
	rows, err := verifyEntries(ctx, s.tx)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (application.Entry, error) {
		var e application.Entry
		r := &e.Record
		err := row.Scan((*pgtype.UUID)(&r.ID), &r.Kind, (*pgtype.UUID)(&r.Target), (*pgtype.UUID)(&r.Job), &r.At, &e.Mirrored)
		return e, err
	})
}
