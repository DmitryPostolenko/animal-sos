package media

import (
	"context"
	"errors"
	"log/slog"
	"time"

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

const maxAttempts = 4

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
	err = tx.QueryRow(ctx, `SELECT m.id,m.case_id,m.owner_id,m.upload_id,m.source_key,m.attempts,u.content_type,u.byte_size
        FROM public.case_media m JOIN public.media_upload_sessions u ON u.id=m.upload_id
        WHERE (m.processing_state='queued' AND m.available_at<=clock_timestamp())
           OR (m.processing_state='processing' AND m.lease_until<=clock_timestamp())
        ORDER BY m.available_at,m.id LIMIT 1 FOR UPDATE OF m SKIP LOCKED`).
		Scan(&job.id, &job.caseID, &job.owner, &job.uploadID, &job.source, &job.attempts, &job.mime, &job.size)
	if errors.Is(err, pgx.ErrNoRows) {
		return job, false, nil
	}
	if err != nil {
		return job, false, err
	}
	if job.attempts >= maxAttempts {
		_, err = tx.Exec(ctx, `UPDATE public.case_media SET processing_state='failed',lease_until=NULL,lease_token=NULL WHERE id=$1`, job.id)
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
	_, err = tx.Exec(ctx, `UPDATE public.case_media SET attempts=$2,lease_token=$3,lease_until=clock_timestamp()+interval '60 seconds',
        processing_state='processing' WHERE id=$1`, job.id, job.attempts, job.token)
	if err != nil {
		return job, true, err
	}
	return job, true, tx.Commit(ctx)
}

func (j mediaJob) derive(ctx context.Context, store ObjectStore, processor Processor) error {
	source, err := store.Read(ctx, j.source, j.size)
	if err != nil {
		return err
	}
	if int64(len(source)) != j.size {
		return ErrInvalidImage
	}
	output, err := processor.Process(ctx, source, j.mime)
	if err != nil {
		return err
	}
	if output.ContentType != "image/jpeg" || len(output.Processed) == 0 || len(output.Processed) > processedLimit ||
		len(output.Preview) == 0 || len(output.Preview) > previewLimit {
		return ErrInvalidImage
	}
	if err = store.PutImmutable(ctx, j.processed, output.ContentType, output.Processed); err != nil {
		return err
	}
	return store.PutImmutable(ctx, j.preview, output.ContentType, output.Preview)
}

func (j mediaJob) finish(ctx context.Context, db *pgxpool.Pool, success, permanent bool) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var accountOK, caseOK, moderationOK bool
	err = tx.QueryRow(ctx, `SELECT status='active' FROM public.identity_accounts WHERE id=$1 FOR SHARE`, j.owner).Scan(&accountOK)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	err = tx.QueryRow(ctx, `SELECT author_id=$2 AND closed_at IS NULL AND visibility<>'hidden' FROM public.cases
        WHERE id=$1 FOR SHARE`, j.caseID, j.owner).Scan(&caseOK)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	err = tx.QueryRow(ctx, `SELECT m.moderation_state<>'blocked' AND u.attached_id=m.id FROM public.case_media m
        JOIN public.media_upload_sessions u ON u.id=m.upload_id WHERE m.id=$1 AND m.case_id=$2 AND m.owner_id=$3 AND u.id=$4
        AND m.processing_state='processing' AND m.lease_token=$5 AND m.lease_until>clock_timestamp() FOR UPDATE OF m,u`,
		j.id, j.caseID, j.owner, j.uploadID, j.token).Scan(&moderationOK)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	state := "queued"
	var processed, preview *string
	switch {
	case !accountOK || !caseOK || !moderationOK:
		state = "failed"
	case success:
		if err = retainObject(ctx, tx, j.processed, 0); err != nil {
			return err
		}
		if err = retainObject(ctx, tx, j.preview, 0); err != nil {
			return err
		}
		processed, preview = &j.processed, &j.preview
		state = "ready"
	case permanent || j.attempts >= maxAttempts:
		state = "failed"
	}
	tag, err := tx.Exec(ctx, `UPDATE public.case_media SET processing_state=$2,processed_key=$3,preview_key=$4,
        lease_token=NULL,lease_until=NULL,available_at=clock_timestamp()+make_interval(secs=>$5)
        WHERE id=$1 AND lease_token=$6 AND lease_until>clock_timestamp()`, j.id, state, processed, preview, j.attempts*3, j.token)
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
	err := db.QueryRow(ctx, `WITH due AS (SELECT object_key FROM public.media_object_cleanup
        WHERE greatest(delete_after,write_until)<=clock_timestamp() ORDER BY greatest(delete_after,write_until),object_key
        LIMIT 1 FOR UPDATE SKIP LOCKED)
        UPDATE public.media_object_cleanup o SET delete_after=clock_timestamp()+interval '1 minute',cleanup_token=$1
        FROM due WHERE o.object_key=due.object_key RETURNING o.object_key`, token).Scan(&key)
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
	_, err = db.Exec(ctx, `WITH removed AS (
        DELETE FROM public.media_object_cleanup WHERE object_key=$1 AND cleanup_token=$2
        AND (sweep_until IS NULL OR sweep_until<=clock_timestamp()) RETURNING object_key)
        UPDATE public.media_object_cleanup SET delete_after=least(sweep_until,clock_timestamp()+interval '1 hour'),cleanup_token=NULL
        WHERE object_key=$1 AND cleanup_token=$2 AND sweep_until>clock_timestamp()`, key, token)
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
	if _, err := db.Exec(ctx, `DELETE FROM public.mobile_media_grants WHERE expires_at<=clock_timestamp()`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `DELETE FROM public.staff_media_grants WHERE expires_at<=clock_timestamp()`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `DELETE FROM public.media_completion_keys WHERE expires_at<=clock_timestamp()`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `DELETE FROM public.media_upload_sessions WHERE attached_id IS NULL AND
        created_at<=clock_timestamp()-interval '24 hours'`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `DELETE FROM public.case_media m USING public.cases c WHERE m.case_id=c.id
        AND c.closed_at<=clock_timestamp()-interval '90 days'`)
	return err
}
