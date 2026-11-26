package deletion

import (
	"context"
	"errors"
	"time"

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
	_, err := tx.Exec(ctx, `CREATE TEMP TABLE recovery_records (
		id uuid PRIMARY KEY, kind text NOT NULL, target_id uuid NOT NULL, job_id uuid UNIQUE,
		recorded_at timestamptz NOT NULL, UNIQUE (kind,target_id)) ON COMMIT DROP`)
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
	err = tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM public.privacy_journal_entries p LEFT JOIN pg_temp.recovery_records r USING (id)
		WHERE (r.id IS NULL AND p.mirrored_at IS NOT NULL)
			OR (r.id IS NOT NULL AND (r.kind,r.target_id,r.job_id,r.recorded_at)
				IS DISTINCT FROM (p.kind,p.target_id,p.job_id,p.recorded_at))
	) OR EXISTS (
		SELECT FROM public.deletion_jobs j LEFT JOIN pg_temp.recovery_records r ON r.job_id=j.id
		LEFT JOIN public.identity_accounts a ON a.id=j.account_id
		LEFT JOIN public.cases c ON c.id=j.case_id
		WHERE r.id IS NULL OR j.requested_at<>r.recorded_at
			OR CASE r.kind WHEN 'delete_account' THEN j.account_id ELSE j.case_id END IS DISTINCT FROM r.target_id
			OR (j.account_id IS NOT NULL AND a.status NOT IN ('deletion_pending','deleted'))
			OR (j.case_id IS NOT NULL AND (c.deletion_requested_at IS NULL OR c.visibility<>'hidden'))
	)`).Scan(&conflict)
	if err != nil {
		return err
	}
	if conflict {
		return errors.New("restored snapshot and privacy journal disagree")
	}

	// Reserve the authenticated identity of every record before account and family
	// revocation triggers cascade. Their usual inserts then resolve to these rows.
	_, err = tx.Exec(ctx, `INSERT INTO public.privacy_journal_entries AS p
		(id,kind,target_id,job_id,recorded_at,mirrored_at)
		SELECT id,kind,target_id,job_id,recorded_at,clock_timestamp() FROM pg_temp.recovery_records
		ON CONFLICT (id) DO UPDATE SET mirrored_at=excluded.mirrored_at WHERE p.mirrored_at IS NULL`)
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
		_, err = tx.Exec(ctx, `UPDATE public.staff_sessions SET revoked_at=$2,step_up_until=NULL
			WHERE id=$1 AND revoked_at IS NULL`, r.Target, r.At)
	case "revoke_staff_grant":
		_, err = tx.Exec(ctx, `WITH revoked AS (
			UPDATE public.staff_grants SET revoked_at=$2 WHERE id=$1 AND revoked_at IS NULL RETURNING account_id
		), revoked_sessions AS (
			UPDATE public.staff_sessions SET revoked_at=$2,step_up_until=NULL
			WHERE account_id IN (SELECT account_id FROM revoked) AND revoked_at IS NULL
		)
		DELETE FROM public.staff_pending WHERE account_id IN (SELECT account_id FROM revoked)`, r.Target, r.At)
	case "disable_push_device":
		_, err = tx.Exec(ctx, `UPDATE public.push_devices
			SET disabled_at=$2,updated_at=$2,token_cipher=NULL,token_digest=NULL,revision=revision+1
			WHERE id=$1 AND disabled_at IS NULL`, r.Target, r.At)
	case "remove_regional_contact":
		_, err = tx.Exec(ctx, `UPDATE public.regional_contacts
			SET removed_at=$2,name=NULL,organization_name=NULL,phone=NULL,url=NULL,
				capabilities='{}'::text[],hours='[]'::jsonb
			WHERE id=$1 AND removed_at IS NULL`, r.Target, r.At)
	default:
		return errors.New("unsupported recovery record")
	}
	return err
}

func (s *Service) replayDeletion(ctx context.Context, tx pgx.Tx, r JournalRecord) error {
	var exists bool
	query := "SELECT EXISTS (SELECT FROM public.cases WHERE id=$1)"
	if r.Kind == "delete_account" {
		query = "SELECT EXISTS (SELECT FROM public.identity_accounts WHERE id=$1)"
	}
	if err := tx.QueryRow(ctx, query, r.Target).Scan(&exists); err != nil || !exists {
		return err
	}
	if r.Kind == "delete_account" {
		_, err := s.startAccount(ctx, tx, r.Target, r)
		return err
	}
	// Journal records intentionally carry no staff identity.
	return s.startCase(ctx, tx, r.Target, pgtype.UUID{}, r)
}
