package deletion

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ReplayJournal applies the authenticated privacy journal to an isolated, migrated
// snapshot. The caller keeps inbound traffic and delivery workers offline until
// cleanup and recovery checks finish. Absent targets are never recreated.
func (s *Service) ReplayJournal(ctx context.Context) error {
	records, err := s.journal.Records()
	if err != nil {
		return err
	}
	return s.replayRecords(ctx, records)
}

func (s *Service) replayRecords(ctx context.Context, records []JournalRecord) error {
	return pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error {
		if err := prepareJournalReplay(ctx, tx, records); err != nil {
			return err
		}
		for _, record := range records {
			if err := s.replayRecord(ctx, tx, record); err != nil {
				return err
			}
		}
		return nil
	})
}

func prepareJournalReplay(ctx context.Context, tx pgx.Tx, records []JournalRecord) error {
	// Constraints reject two authenticated entries claiming the same target or job.
	_, err := postgres.CreateReplayTable(ctx, tx)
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
			return []any{r.ID, r.Kind, r.Target, r.Job, r.At}, nil
		}))
	if err != nil {
		return err
	}

	var conflict bool
	err = postgres.CheckReplay(ctx, tx).Scan(&conflict)
	if err != nil {
		return err
	}
	if conflict {
		return errors.New("restored snapshot and privacy journal disagree")
	}

	// Reserve the authenticated identity of every record before account and family
	// revocation triggers cascade. Their usual inserts then resolve to these rows.
	_, err = postgres.SaveReplay(ctx, tx)
	return err
}

func (s *Service) replayRecord(ctx context.Context, tx pgx.Tx, r JournalRecord) error {
	var err error
	switch r.Kind {
	case "delete_account", "delete_case":
		return s.replayDeletion(ctx, tx, r)
	case "revoke_mobile_family":
		q := sqlc.New(tx)
		at := pgtype.Timestamptz{Time: r.At, Valid: true}
		if err := q.RevokeIdentityFamily(ctx, sqlc.RevokeIdentityFamilyParams{ID: r.Target, RevokedAt: at}); err != nil {
			return err
		}
		return q.DeleteIdentityReplayForFamily(ctx, r.Target)
	case "revoke_staff_session":
		_, err = postgres.ReplaySessions(ctx, tx, r.Target, r.At)
	case "revoke_staff_grant":
		_, err = postgres.ReplayGrants(ctx, tx, r.Target, r.At)
	case "disable_push_device":
		_, err = postgres.ReplayDevices(ctx, tx, r.Target, r.At)
	case "remove_regional_contact":
		_, err = postgres.ReplayContacts(ctx, tx, r.Target, r.At)
	default:
		return errors.New("unsupported recovery record")
	}
	return err
}

func (s *Service) replayDeletion(ctx context.Context, tx pgx.Tx, r JournalRecord) error {
	var exists bool
	if err := postgres.TargetExists(ctx, tx, r.Target, r.Kind).Scan(&exists); err != nil || !exists {
		return err
	}
	if r.Kind == "delete_account" {
		_, err := s.startAccount(ctx, tx, r.Target, r)
		return err
	}
	// Journal records intentionally carry no staff identity.
	return s.startCase(ctx, tx, r.Target, pgtype.UUID{}, r)
}
