package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Prepare(ctx context.Context, records []domain.Record) error {
	tx := s.tx
	// Constraints reject two authenticated entries claiming the same target or job.
	_, err := createReplayTable(ctx, tx)
	if err != nil {
		return err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"recovery_records"},
		[]string{"id", "kind", "target_id", "job_id", "recorded_at"},
		pgx.CopyFromSlice(len(records), func(i int) ([]any, error) {
			r := records[i]
			if !r.At.Equal(r.At.Truncate(time.Microsecond)) {
				return nil, errors.New("invalid journal timestamp precision")
			}
			return []any{pgtype.UUID(r.ID), r.Kind, pgtype.UUID(r.Target), pgtype.UUID(r.Job), r.At}, nil
		}))
	if err != nil {
		return err
	}

	var conflict bool
	err = checkReplay(ctx, tx).Scan(&conflict)
	if err != nil {
		return err
	}
	if conflict {
		return errors.New("restored snapshot and privacy journal disagree")
	}

	// Reserve the authenticated identity of every record before account and family
	// revocation triggers cascade. Their usual inserts then resolve to these rows.
	_, err = saveReplay(ctx, tx)
	return err
}

func (s Store) Exists(ctx context.Context, id value.ID, kind string) (bool, error) {
	var exists bool
	err := targetExists(ctx, s.tx, pgtype.UUID(id), kind).Scan(&exists)
	return exists, err
}

func (s Store) RevokeFamily(ctx context.Context, id value.ID, at time.Time) error {
	q := sqlc.New(s.tx)
	if err := q.RevokeIdentityFamily(ctx, sqlc.RevokeIdentityFamilyParams{ID: pgtype.UUID(id), RevokedAt: pgtype.Timestamptz{Time: at, Valid: true}}); err != nil {
		return err
	}
	return q.DeleteIdentityReplayForFamily(ctx, pgtype.UUID(id))
}

func (s Store) RevokeSessions(ctx context.Context, id value.ID, at time.Time) error {
	_, err := replaySessions(ctx, s.tx, pgtype.UUID(id), at)
	return err
}

func (s Store) RevokeGrants(ctx context.Context, id value.ID, at time.Time) error {
	_, err := replayGrants(ctx, s.tx, pgtype.UUID(id), at)
	return err
}

func (s Store) DisableDevices(ctx context.Context, id value.ID, at time.Time) error {
	_, err := replayDevices(ctx, s.tx, pgtype.UUID(id), at)
	return err
}

func (s Store) RemoveContacts(ctx context.Context, id value.ID, at time.Time) error {
	_, err := replayContacts(ctx, s.tx, pgtype.UUID(id), at)
	return err
}
