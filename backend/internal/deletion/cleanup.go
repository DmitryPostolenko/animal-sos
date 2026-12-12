package deletion

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type cleanupJob struct {
	id, account, caseID pgtype.UUID
	erased              bool
}

// ProcessCleanup advances one job. A row lock owns the attempt; the savepoint
// lets a failed erasure roll back without losing its durable retry schedule.
func (s *Service) ProcessCleanup(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var found bool
	var failure error
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var job cleanupJob
		err := postgres.LockCleanupJob(ctx, tx).
			Scan(&job.id, &job.account, &job.caseID, &job.erased)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		failure = pgx.BeginFunc(ctx, tx, func(work pgx.Tx) error {
			// Abort an individual blocked/expensive statement inside the savepoint
			// while the outer transaction still has time to record the retry.
			if _, err := postgres.SetCleanupTimeouts(ctx, work); err != nil {
				return err
			}
			return job.advance(ctx, work)
		})
		if failure == nil {
			return nil
		}
		_, err = postgres.FailCleanup(ctx, tx, job.id)
		return err
	})
	return found, errors.Join(err, failure)
}

type cleanupStore struct {
	job cleanupJob
	tx  pgx.Tx
}

func (j cleanupJob) advance(ctx context.Context, tx pgx.Tx) error {
	return application.Advance(ctx, cleanupStore{job: j, tx: tx}, j.erased)
}

func (r cleanupStore) Erase(ctx context.Context) (bool, error) { return r.job.erase(ctx, r.tx) }
func (r cleanupStore) Continue(ctx context.Context) error {
	_, err := postgres.StartCleanup(ctx, r.tx, r.job.id)
	return err
}

func (r cleanupStore) ExpediteObjects(ctx context.Context) error {
	_, err := postgres.ExpediteObjectCleanup(ctx, r.tx, r.job.id)
	return err
}

func (r cleanupStore) PendingObjects(ctx context.Context) (bool, error) {
	var pending bool
	err := postgres.ObjectsPending(ctx, r.tx, r.job.id).Scan(&pending)
	return pending, err
}

func (r cleanupStore) AwaitObjects(ctx context.Context) error {
	_, err := postgres.AwaitObjects(ctx, r.tx, r.job.id)
	return err
}

func (r cleanupStore) Complete(ctx context.Context) error {
	if _, err := postgres.ClearJobObjects(ctx, r.tx, r.job.id); err != nil {
		return err
	}
	_, err := postgres.CompleteCleanup(ctx, r.tx, r.job.id)
	return err
}

func (j cleanupJob) erase(ctx context.Context, tx pgx.Tx) (bool, error) {
	if j.caseID.Valid {
		var marked bool
		err := postgres.LockCase(ctx, tx, j.caseID).Scan(&marked)
		if err != nil {
			return false, err
		}
		if !marked {
			return false, ErrNotDeletable
		}
		return true, postgres.EraseCase(ctx, tx, j.caseID)
	}
	var inactive bool
	if err := postgres.LockAccount(ctx, tx, j.account).Scan(&inactive); err != nil {
		return false, err
	}
	if !inactive {
		return false, ErrNotDeletable
	}

	// Each authored case is a separate committed work unit. The deletion
	// marker was written together with the coordination handoff at intake.
	var id pgtype.UUID
	var marked bool
	err := postgres.NextAccountCase(ctx, tx, j.account).Scan(&id, &marked)
	if err == nil {
		if !marked {
			return false, ErrNotDeletable
		}
		return false, postgres.EraseCase(ctx, tx, id)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	return true, postgres.EraseAccount(ctx, tx, j.account)
}

// Limit time spent away from the journal and explicit deletion requests.
// Commit each case separately so an interrupted sweep retains its progress.
const retentionBatchSize = 16

func (s *Service) PruneRetention(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	_, err := postgres.PruneAudit(ctx, s.db)
	if err != nil {
		return err
	}
	for range retentionBatchSize {
		found := false
		err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			var id pgtype.UUID
			err := postgres.NextRetentionCase(ctx, tx).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			found = true
			return postgres.EraseCase(ctx, tx, id)
		})
		if err != nil || !found {
			return err
		}
	}
	return nil
}
