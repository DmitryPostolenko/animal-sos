package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasurebatch"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type cleanupJob struct {
	id, account, caseID pgtype.UUID
	erased              bool
}

// Queue advances one job. A row lock owns the attempt; the savepoint
// lets a failed erasure roll back without losing its durable retry schedule.
type Queue struct {
	Pool         *pgxpool.Pool
	Observation  erasurebatch.CaseObservationDeletion
	Outbox       erasurebatch.CaseOutboxDeletion
	SenderOutbox erasurebatch.SenderOutboxDeletion
}

func (s Queue) Attempt(ctx context.Context, apply func(context.Context, application.CleanupStore, bool) error) (bool, error) {
	var found bool
	var failure error
	err := unitofwork.Run(ctx, s.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var job cleanupJob
		err := lockCleanupJob(ctx, tx).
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
			if _, err := setCleanupTimeouts(ctx, work); err != nil {
				return err
			}
			return apply(ctx, cleanupStore{job: job, tx: work, observation: s.Observation, outbox: s.Outbox, senderOutbox: s.SenderOutbox}, job.erased)
		})
		if failure == nil {
			return nil
		}
		_, err = failCleanup(ctx, tx, job.id)
		return err
	})
	return found, errors.Join(err, failure)
}

type cleanupStore struct {
	job          cleanupJob
	tx           pgx.Tx
	observation  erasurebatch.CaseObservationDeletion
	outbox       erasurebatch.CaseOutboxDeletion
	senderOutbox erasurebatch.SenderOutboxDeletion
}

func (r cleanupStore) TargetCase() value.ID { return value.ID(r.job.caseID) }

func (r cleanupStore) LockMarkedCase(ctx context.Context, id value.ID) (bool, error) {
	var marked bool
	err := lockCase(ctx, r.tx, pgtype.UUID(id)).Scan(&marked)
	return marked, err
}

func (r cleanupStore) LockInactiveAccount(ctx context.Context) (bool, error) {
	var inactive bool
	err := lockAccount(ctx, r.tx, r.job.account).Scan(&inactive)
	return inactive, err
}

func (r cleanupStore) NextAuthoredCase(ctx context.Context) (value.ID, bool, error) {
	var id pgtype.UUID
	var marked bool
	err := nextAccountCase(ctx, r.tx, r.job.account).Scan(&id, &marked)
	if errors.Is(err, pgx.ErrNoRows) {
		return value.ID{}, false, nil
	}
	return value.ID(id), marked, err
}

func (r cleanupStore) EraseCase(ctx context.Context, id value.ID) error {
	return eraseCase(ctx, r.tx, pgtype.UUID(id), r.observation, r.outbox)
}

func (r cleanupStore) EraseAccount(ctx context.Context) error {
	return eraseAccount(ctx, r.tx, r.job.account, r.senderOutbox)
}

func (r cleanupStore) Continue(ctx context.Context) error {
	_, err := startCleanup(ctx, r.tx, r.job.id)
	return err
}

func (r cleanupStore) ExpediteObjects(ctx context.Context) error {
	_, err := expediteObjectCleanup(ctx, r.tx, r.job.id)
	return err
}

func (r cleanupStore) PendingObjects(ctx context.Context) (bool, error) {
	var pending bool
	err := objectsPending(ctx, r.tx, r.job.id).Scan(&pending)
	return pending, err
}

func (r cleanupStore) AwaitObjects(ctx context.Context) error {
	_, err := awaitObjects(ctx, r.tx, r.job.id)
	return err
}

func (r cleanupStore) Complete(ctx context.Context) error {
	if _, err := clearJobObjects(ctx, r.tx, r.job.id); err != nil {
		return err
	}
	_, err := completeCleanup(ctx, r.tx, r.job.id)
	return err
}

func (s Queue) PruneAudit(ctx context.Context) error { _, err := pruneAudit(ctx, s.Pool); return err }
func (s Queue) PruneCase(ctx context.Context) (bool, error) {
	found := false
	err := unitofwork.Run(ctx, s.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var id pgtype.UUID
		err := nextRetentionCase(ctx, tx).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		return eraseCase(ctx, tx, id, s.Observation, s.Outbox)
	})
	return found, err
}
