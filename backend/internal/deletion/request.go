package deletion

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrNotDeletable = errors.New("target is unavailable for deletion")

type deletionCase struct {
	ID       pgtype.UUID
	Region   pgtype.UUID
	Authored bool
	Assigned bool
	Open     bool
	Messages bool
}

func (s *Service) StartAccountTx(ctx context.Context, tx pgx.Tx, account pgtype.UUID) (Receipt, error) {
	return s.startAccount(ctx, tx, account, JournalRecord{})
}

func (s *Service) startAccount(ctx context.Context, tx pgx.Tx, account pgtype.UUID, prior JournalRecord) (Receipt, error) {
	var result Receipt
	var status string
	if err := tx.QueryRow(ctx, "SELECT status FROM public.identity_accounts WHERE id=$1 FOR NO KEY UPDATE",
		account).Scan(&status); err != nil {
		return result, err
	}
	result, err := readReceipt(ctx, tx, account, pgtype.UUID{})
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return result, err
	}
	if status != "active" && status != "suspended" {
		return result, ErrNotDeletable
	}
	rows, err := tx.Query(ctx, `SELECT c.id,c.region_id,c.author_id=$1 AND c.deletion_requested_at IS NULL,
        related.assigned,c.closed_at IS NULL,related.messages
		FROM public.cases c
		CROSS JOIN LATERAL (
		    SELECT EXISTS (SELECT 1 FROM public.case_assignments a WHERE a.case_id=c.id AND a.responder_id=$1 AND a.ended_at IS NULL) AS assigned,
		           EXISTS (SELECT 1 FROM public.case_messages m WHERE m.case_id=c.id AND m.sender_id=$1) AS messages
		) related
		WHERE (c.author_id=$1 AND c.deletion_requested_at IS NULL) OR related.assigned OR related.messages
		ORDER BY c.id FOR UPDATE OF c`, account)
	if err != nil {
		return result, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[deletionCase])
	if err != nil {
		return result, err
	}
	region, err := requestRegion(ctx, tx, account, items)
	if err != nil {
		return result, err
	}
	record, result, err := s.createJob(ctx, tx, "delete_account", account, pgtype.UUID{}, region, prior)
	if err != nil {
		return Receipt{}, err
	}
	at := pgtype.Timestamptz{Time: result.RequestedAt, Valid: true}
	queries := sqlc.New(tx)
	for _, item := range items {
		if item.Authored || item.Assigned {
			if err = releaseCoordination(ctx, tx, queries, account, item, at); err != nil {
				return Receipt{}, err
			}
		}
		if item.Messages {
			if _, err = tx.Exec(ctx, "UPDATE public.cases SET chat_moderation_revision=chat_moderation_revision+1 WHERE id=$1", item.ID); err != nil {
				return Receipt{}, err
			}
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE public.identity_accounts SET status='deletion_pending',suspension_region_id=NULL WHERE id=$1`, account); err != nil {
		return Receipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM public.in_app_notifications WHERE recipient_id=$1`, account); err != nil {
		return Receipt{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE public.staff_grants SET revoked_at=clock_timestamp() WHERE account_id=$1 AND revoked_at IS NULL`, account); err != nil {
		return Receipt{}, err
	}
	if err = trackMedia(ctx, tx, result.ID, account, pgtype.UUID{}); err != nil {
		return Receipt{}, err
	}
	if err = s.persistRecord(ctx, tx, record, prior.ID.Valid); err != nil {
		return Receipt{}, err
	}
	return result, nil
}

func (s *Service) StartCaseTx(ctx context.Context, tx pgx.Tx, id, actor pgtype.UUID) error {
	return s.startCase(ctx, tx, id, actor, JournalRecord{})
}

func (s *Service) startCase(ctx context.Context, tx pgx.Tx, id, actor pgtype.UUID, prior JournalRecord) error {
	item := deletionCase{ID: id, Authored: true}
	if err := tx.QueryRow(ctx, "SELECT region_id,closed_at IS NULL FROM public.cases WHERE id=$1 FOR UPDATE", id).
		Scan(&item.Region, &item.Open); err != nil {
		return err
	}
	_, err := readReceipt(ctx, tx, pgtype.UUID{}, id)
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	record, result, err := s.createJob(ctx, tx, "delete_case", pgtype.UUID{}, id, item.Region, prior)
	if err != nil {
		return err
	}
	at := pgtype.Timestamptz{Time: result.RequestedAt, Valid: true}
	if err = releaseCoordination(ctx, tx, sqlc.New(tx), actor, item, at); err != nil {
		return err
	}
	if err = trackMedia(ctx, tx, result.ID, pgtype.UUID{}, id); err != nil {
		return err
	}
	return s.persistRecord(ctx, tx, record, prior.ID.Valid)
}

func readReceipt(ctx context.Context, tx pgx.Tx, accountID, caseID pgtype.UUID) (Receipt, error) {
	result := Receipt{Status: "requested", ExceptionCodes: []string{}}
	err := tx.QueryRow(ctx, `SELECT id,requested_at,cleanup_due_at FROM public.deletion_jobs WHERE account_id=$1 OR case_id=$2`,
		accountID, caseID).Scan(&result.ID, &result.RequestedAt, &result.CleanupDueAt)
	return result, err
}

func requestRegion(ctx context.Context, tx pgx.Tx, account pgtype.UUID, items []deletionCase) (pgtype.UUID, error) {
	var region pgtype.UUID
	for _, item := range items {
		if !item.Authored && !item.Assigned {
			continue
		}
		if region.Valid && region != item.Region {
			return pgtype.UUID{}, nil
		}
		region = item.Region
	}
	if region.Valid {
		return region, nil
	}
	err := tx.QueryRow(ctx, `SELECT coalesce(p.region_id,a.suspension_region_id) FROM public.identity_accounts a
		LEFT JOIN public.responder_profiles p ON p.user_id=a.id WHERE a.id=$1`, account).Scan(&region)
	return region, err
}

func (s *Service) createJob(ctx context.Context, tx pgx.Tx, kind string, account, id, region pgtype.UUID, prior JournalRecord) (JournalRecord, Receipt, error) {
	record := prior
	target := account
	if !target.Valid {
		target = id
	}
	if !record.ID.Valid {
		if s.journal == nil {
			return record, Receipt{}, errors.New("deletion journal is unavailable")
		}
		// The same target must reuse its durable intent after ambiguous SQL commit.
		digest := sha256.Sum256([]byte("animal-sos/deletion/v1/" + kind + "/" + target.String()))
		id := pgtype.UUID{Valid: true}
		copy(id.Bytes[:], digest[:16])
		id.Bytes[6] = (id.Bytes[6] & 0x0f) | 0x80
		id.Bytes[8] = (id.Bytes[8] & 0x3f) | 0x80
		saved, err := s.journal.readRecord(id.String() + ".record")
		switch {
		case err == nil:
			if saved.Target != target || saved.Kind != kind || saved.Job != id {
				return record, Receipt{}, errors.New("deletion journal intent differs")
			}
			record = saved
		case errors.Is(err, os.ErrNotExist):
			record = JournalRecord{Version: journalVersion, ID: id, Job: id, Target: target, Kind: kind}
			if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&record.At); err != nil {
				return record, Receipt{}, err
			}
		default:
			return record, Receipt{}, err
		}
	}
	record.At = record.At.UTC().Truncate(time.Microsecond)
	result := Receipt{ID: record.Job, Status: "requested", RequestedAt: record.At,
		CleanupDueAt: record.At.Add(cleanupWindow), ExceptionCodes: []string{}}
	_, err := tx.Exec(ctx, `INSERT INTO public.deletion_jobs (id,account_id,case_id,region_id,requested_at,cleanup_due_at,available_at)
		VALUES ($1,$2,$3,$4,$5,$6,clock_timestamp())`,
		result.ID, account, id, region, result.RequestedAt, result.CleanupDueAt)
	return record, result, err
}

func releaseCoordination(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, actor pgtype.UUID, item deletionCase, at pgtype.Timestamptz) error {
	assignment, err := q.ReadActiveCaseAssignment(ctx, item.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if assignment.ID.Valid {
		if err = cases.ReleaseCaseLifecycle(ctx, q, item.ID, assignment.ID, actor, "deletion_requested", at); err != nil {
			return err
		}
		if err = q.QueueAssignmentHandoff(ctx, item.ID); err != nil {
			return err
		}
	}
	if !item.Authored {
		return nil
	}
	if _, err = tx.Exec(ctx, `UPDATE public.cases SET deletion_requested_at=coalesce(deletion_requested_at,$2),
		visibility='hidden',moderation_state='hidden',version=least(version+1,9007199254740991),updated_at=$2
		WHERE id=$1`, item.ID, at); err != nil {
		return err
	}
	if item.Open {
		if _, err = tx.Exec(ctx, `INSERT INTO public.operator_tasks (region_id,case_id,kind,dispatch_generation,due_at)
			SELECT region_id,id,'account_deletion_review',dispatch_generation,clock_timestamp()
			FROM public.cases WHERE id=$1 ON CONFLICT DO NOTHING`, item.ID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE public.case_media SET processing_state='deleted' WHERE case_id=$1 AND processing_state<>'deleted'`, item.ID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM public.in_app_notifications WHERE case_id=$1", item.ID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE public.outbox_jobs j SET status='superseded',lease_until=NULL,lease_token=NULL,last_error_code='GRANT_OR_EVENT_STALE'
		FROM public.case_events e WHERE e.id=j.event_id AND e.case_id=$1 AND j.status IN ('pending','leased','failed')`, item.ID)
	return err
}

func trackMedia(ctx context.Context, tx pgx.Tx, job, account, id pgtype.UUID) error {
	_, err := tx.Exec(ctx, `WITH tracked AS (
        INSERT INTO public.deletion_job_objects (job_id,object_key)
		SELECT $1,object_key FROM (
            SELECT object_key FROM public.media_object_cleanup WHERE owner_id=$2 OR case_id=$3
            UNION
			SELECT upload.quarantine_key AS object_key FROM public.media_upload_sessions upload
			WHERE upload.owner_id=$2 OR upload.case_id=$3
			UNION
			SELECT key.object_key FROM public.case_media m
			CROSS JOIN LATERAL unnest(ARRAY[m.source_key,m.processed_key,m.preview_key,
				'processed/'||m.lease_token::text,'preview/'||m.lease_token::text]) key(object_key)
			WHERE (m.owner_id=$2 OR m.case_id=$3) AND key.object_key IS NOT NULL
		) objects ON CONFLICT DO NOTHING RETURNING object_key
        )
        UPDATE public.media_object_cleanup o SET delete_after=least(o.delete_after,clock_timestamp())
        FROM tracked WHERE o.object_key=tracked.object_key`, job, account, id)
	return err
}

func (s *Service) persistRecord(ctx context.Context, tx pgx.Tx, record JournalRecord, replay bool) error {
	if s.journal == nil {
		return errors.New("deletion journal is unavailable")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO public.privacy_journal_entries (id,kind,target_id,job_id,recorded_at,mirrored_at)
		VALUES ($1,$2,$3,$4,$5,clock_timestamp()) ON CONFLICT (kind,target_id) DO NOTHING`,
		record.ID, record.Kind, record.Target, record.Job, record.At); err != nil {
		return err
	}
	if replay {
		return nil
	}
	return s.journal.Write(record)
}
