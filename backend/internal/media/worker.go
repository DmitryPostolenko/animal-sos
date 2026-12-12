package media

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/media/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/media/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type mediaJob struct {
	id, owner, caseID, uploadID, token pgtype.UUID
	source, mime, processed, preview   string
	size                               int64
	attempts                           int
}

const maxAttempts = domain.MaxAttempts

// ProcessNext runs one recoverable processing attempt. All object I/O and
// decoding run outside the database transactions that claim and publish it.
func ProcessNext(ctx context.Context, db *pgxpool.Pool, store ObjectStore, processor Processor) (bool, error) {
	job, found, err := claim(ctx, db)
	if err != nil || !found || !job.token.Valid {
		return found, err
	}
	work, cancel := context.WithTimeout(ctx, 45*time.Second)
	err = job.derive(work, store, processor)
	cancel()
	permanent := errors.Is(err, ErrInvalidImage) || errors.Is(err, ErrObjectTooLarge) || errors.Is(err, ErrObjectMissing)
	return true, job.finish(ctx, db, err == nil, permanent)
}

func claim(ctx context.Context, db *pgxpool.Pool) (job mediaJob, found bool, err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return job, false, err
	}
	defer tx.Rollback(ctx)
	err = postgres.ClaimMedia(ctx, tx).
		Scan(&job.id, &job.caseID, &job.owner, &job.uploadID, &job.source, &job.attempts, &job.mime, &job.size)
	if errors.Is(err, pgx.ErrNoRows) {
		return job, false, nil
	}
	if err != nil {
		return job, false, err
	}
	if job.attempts >= maxAttempts {
		_, err = postgres.FailExhaustedJob(ctx, tx, job.id)
		if err != nil {
			return job, true, err
		}
		return job, true, tx.Commit(ctx)
	}
	job.token = newID()
	job.processed = "processed/" + job.token.String()
	job.preview = "preview/" + job.token.String()
	for _, key := range []string{job.processed, job.preview} {
		if err = stageObject(ctx, tx, key, job.owner, job.caseID); err != nil {
			return job, true, err
		}
	}
	job.attempts++
	_, err = postgres.LeaseMedia(ctx, tx, job.id, job.attempts, job.token)
	if err != nil {
		return job, true, err
	}
	return job, true, tx.Commit(ctx)
}

func (j mediaJob) derive(ctx context.Context, store ObjectStore, processor Processor) error {
	photo := application.Photo{Source: j.source, Processed: j.processed, Preview: j.preview, MIME: j.mime, Size: j.size}
	return photo.Derive(ctx, store, processor)
}

func (j mediaJob) finish(ctx context.Context, db *pgxpool.Pool, success, permanent bool) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var accountOK, caseOK, moderationOK bool
	err = postgres.LockOwner(ctx, tx, j.owner).Scan(&accountOK)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	err = postgres.LockCase(ctx, tx, j.caseID, j.owner).Scan(&caseOK)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	err = postgres.LockMedia(ctx, tx, postgres.LockMediaParams{
		ID:       j.id,
		CaseID:   j.caseID,
		Owner:    j.owner,
		UploadID: j.uploadID,
		Token:    j.token,
	}).Scan(&moderationOK)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	state := domain.Completion{OwnerActive: accountOK, CaseActive: caseOK, Allowed: moderationOK, Success: success, Permanent: permanent, Attempts: j.attempts}.State()
	var processed, preview *string
	if state == "ready" {
		if err = retainObject(ctx, tx, j.processed, 0); err != nil {
			return err
		}
		if err = retainObject(ctx, tx, j.preview, 0); err != nil {
			return err
		}
		processed, preview = &j.processed, &j.preview
	}
	tag, err := postgres.CompleteMedia(ctx, tx, postgres.CompleteMediaParams{
		ID:           j.id,
		State:        state,
		Processed:    processed,
		Preview:      preview,
		RetrySeconds: j.attempts * 3,
		Token:        j.token,
	})
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return nil
	} // Roll back staged retention if this lease expired under lock.
	return tx.Commit(ctx)
}

// CleanupNext claims a durable intent, then performs the idempotent delete outside the lock.
// Quarantine keeps a reaper after its first delete for uploads which began before PUT expiry.
func CleanupNext(ctx context.Context, db *pgxpool.Pool, store ObjectStore) (bool, error) {
	token := newID()
	var key string
	err := postgres.ClaimCleanup(ctx, db, token).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	remove, cancel := context.WithTimeout(ctx, 30*time.Second)
	err = store.Delete(remove, key)
	cancel()
	if err != nil && !errors.Is(err, ErrObjectMissing) {
		return true, err
	}
	_, err = postgres.ReleaseObject(ctx, db, key, token)
	return true, err
}

func RunWorker(ctx context.Context, db *pgxpool.Pool, logger *slog.Logger, store ObjectStore, processor Processor) {
	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	var nextHousekeeping time.Time
	for ctx.Err() == nil {
		if time.Now().After(nextHousekeeping) {
			if err := prune(ctx, db); err != nil && ctx.Err() == nil {
				logger.Error("media retention sweep failed")
			}
			nextHousekeeping = time.Now().Add(time.Minute)
		}
		worked, err := ProcessNext(ctx, db, store, processor)
		cleaned, cleanErr := CleanupNext(ctx, db, store)
		if (err != nil || cleanErr != nil) && ctx.Err() == nil {
			logger.Error("private media worker operation failed")
		}
		if err == nil && cleanErr == nil && (worked || cleaned) {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
		}
	}
}

func prune(ctx context.Context, db *pgxpool.Pool) error {
	if _, err := postgres.PruneGrants(ctx, db); err != nil {
		return err
	}
	if _, err := postgres.PruneStaffGrants(ctx, db); err != nil {
		return err
	}
	_, err := postgres.PruneKeys(ctx, db)
	if err != nil {
		return err
	}
	_, err = postgres.PruneUploads(ctx, db)
	if err != nil {
		return err
	}
	_, err = postgres.PruneMedia(ctx, db)
	return err
}
