package media

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type upload struct {
	id, caseID             pgtype.UUID
	raw, mime, sensitivity string
	size                   int64
	expires                time.Time
}

func (s *service) authorized(r *http.Request, run func(pgx.Tx, pgtype.UUID) error) error {
	return s.withSession(r, func(tx pgx.Tx, actor, _ pgtype.UUID) error { return run(tx, actor) })
}

func (s *service) withSession(r *http.Request, run func(pgx.Tx, pgtype.UUID, pgtype.UUID) error) error {
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SET LOCAL lock_timeout='2000ms'"); err != nil {
		return err
	}
	owner, family, err := s.auth.ActiveSessionInTx(r, sqlc.New(tx))
	if err != nil {
		return err
	}
	if err = run(tx, owner, family); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Account, case, then attachment is the common lock order for final authorization.
func reporterCase(ctx context.Context, tx pgx.Tx, id, owner pgtype.UUID) (bool, error) {
	var active bool
	err := tx.QueryRow(ctx, `SELECT closed_at IS NULL FROM public.cases WHERE id=$1 AND author_id=$2 AND visibility <> 'hidden'
        AND (closed_at IS NULL OR closed_at > clock_timestamp() - interval '90 days') FOR UPDATE`, id, owner).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, missing
	}
	return active, err
}

func checkQuota(ctx context.Context, tx pgx.Tx, caseID pgtype.UUID, extraCount int, extraBytes int64) error {
	var count int
	var size int64
	err := tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(u.byte_size),0)::bigint FROM public.media_upload_sessions u
        LEFT JOIN public.case_media m ON m.upload_id=u.id WHERE u.case_id=$1 AND
        ((u.attached_id IS NULL AND u.expires_at>clock_timestamp()) OR m.processing_state <> 'deleted')`, caseID).Scan(&count, &size)
	if err != nil {
		return err
	}
	if count+extraCount > 3 || size+extraBytes > 3*maxUploadBytes {
		return quota
	}
	return nil
}

// ActiveAccountInTx serializes this owner's upload counters across all cases.
func (s *service) rate(ctx context.Context, tx pgx.Tx, owner pgtype.UUID, operation string, limit int) error {
	scope := s.digest("media-rate-"+operation, owner.Bytes[:])
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.identity_rate_events WHERE scope_key=$1
        AND created_at>clock_timestamp()-interval '1 minute'`, scope).Scan(&count); err != nil {
		return err
	}
	if count >= limit {
		return slowDown
	}
	_, err := tx.Exec(ctx, `INSERT INTO public.identity_rate_events(scope_key,created_at) VALUES($1,clock_timestamp())`, scope)
	return err
}

func (s *service) reserve(r *http.Request, caseID pgtype.UUID, key string, cmd command) (u upload, err error) {
	ctx := r.Context()
	keyHash := s.digest("media-create-key", []byte(key))
	body, _ := json.Marshal(cmd)
	digest := s.digest("media-create-command", append(caseID.Bytes[:16:16], body...))
	err = s.authorized(r, func(tx pgx.Tx, owner pgtype.UUID) error {
		active, err := reporterCase(ctx, tx, caseID, owner)
		if err != nil {
			return err
		}
		if !active {
			return missing
		}
		if !s.writesEnabled {
			return readOnly
		}
		var stored []byte
		var live bool
		err = tx.QueryRow(ctx, `SELECT id,quarantine_key,expires_at,command_digest,expires_at>clock_timestamp()
            FROM public.media_upload_sessions WHERE owner_id=$1 AND create_key=$2`, owner, keyHash).Scan(&u.id, &u.raw, &u.expires, &stored, &live)
		if err == nil {
			if !hmac.Equal(digest, stored) {
				return reused
			}
			if !live {
				return expired
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err = checkQuota(ctx, tx, caseID, 1, cmd.ByteSize); err != nil {
			return err
		}
		if err = s.rate(ctx, tx, owner, "create", 12); err != nil {
			return err
		}
		u.raw = "quarantine/" + newID().String()
		err = tx.QueryRow(ctx, `INSERT INTO public.media_upload_sessions
            (case_id,owner_id,create_key,command_digest,content_type,byte_size,sensitivity,suspected_cruelty,quarantine_key,expires_at)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,date_trunc('second',clock_timestamp())+interval '10 minutes')
            RETURNING id,expires_at`, caseID, owner, keyHash, digest, cmd.ContentType, cmd.ByteSize, cmd.Sensitivity, cmd.SuspectedCruelty, u.raw).Scan(&u.id, &u.expires)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO public.media_object_cleanup(object_key,delete_after,write_until,sweep_until,owner_id,case_id)
            VALUES($1,$2::timestamptz+interval '1 minute',$2,$2::timestamptz+interval '48 hours',$3,$4)`, u.raw, u.expires, owner, caseID)
		return err
	})
	return
}

type completion struct {
	upload
	snapshot string
	state    State
}

func (s *service) bind(r *http.Request, id pgtype.UUID, key string) (State, error) {
	ctx := r.Context()
	k := s.digest("media-complete-key", []byte(key))
	b := completion{snapshot: "accepted/" + newID().String()}
	err := s.authorized(r, func(tx pgx.Tx, owner pgtype.UUID) error {
		if err := b.inspect(ctx, tx, id, owner, k); err != nil {
			return err
		}
		if !s.writesEnabled {
			if b.state.ID.Valid {
				return nil
			}
			return readOnly
		}
		if b.state.ID.Valid {
			return s.recordKey(ctx, tx, owner, id, k)
		}
		if err := s.rate(ctx, tx, owner, "complete", 30); err != nil {
			return err
		}
		return stageObject(ctx, tx, b.snapshot, owner, b.caseID)
	})
	if err != nil || b.state.ID.Valid {
		return b.state, err
	}
	expected := b.upload
	data, err := s.store.Read(ctx, b.raw, b.size)
	if errors.Is(err, ErrObjectMissing) {
		return State{}, unavailableObject
	}
	if errors.Is(err, ErrObjectTooLarge) {
		return State{}, invalid
	}
	if err != nil {
		return State{}, err
	}
	if int64(len(data)) != b.size {
		return State{}, invalid
	}
	if err = s.store.PutImmutable(ctx, b.snapshot, b.mime, data); err != nil {
		return State{}, err
	}

	// Quarantine can be overwritten as soon as Read returns. Only this immutable
	// candidate is eligible for attachment, and competing unused candidates expire.
	err = s.authorized(r, func(tx pgx.Tx, owner pgtype.UUID) error {
		if err := b.inspect(ctx, tx, id, owner, k); err != nil {
			return err
		}
		if !b.state.ID.Valid {
			if b.upload != expected {
				return missing
			}
			if err := checkQuota(ctx, tx, b.caseID, 0, 0); err != nil {
				return err
			}
			if err := retainObject(ctx, tx, b.snapshot, 24*time.Hour); err != nil {
				return err
			}
			err := tx.QueryRow(ctx, `INSERT INTO public.case_media(upload_id,case_id,owner_id,source_key,sensitivity)
                VALUES($1,$2,$3,$4,$5) RETURNING id,processing_state,moderation_state,sensitivity`, id, b.caseID, owner, b.snapshot, b.sensitivity).
				Scan(&b.state.ID, &b.state.ProcessingState, &b.state.ModerationState, &b.state.Sensitivity)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `UPDATE public.media_upload_sessions SET attached_id=$2 WHERE id=$1`, id, b.state.ID); err != nil {
				return err
			}
		}
		return s.recordKey(ctx, tx, owner, id, k)
	})
	return b.state, err
}

func (b *completion) inspect(ctx context.Context, tx pgx.Tx, id, owner pgtype.UUID, k []byte) error {
	err := tx.QueryRow(ctx, `SELECT case_id FROM public.media_upload_sessions WHERE id=$1 AND owner_id=$2`, id, owner).Scan(&b.caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	if err != nil {
		return err
	}
	active, err := reporterCase(ctx, tx, b.caseID, owner)
	if err != nil {
		return err
	}
	var live, attached bool
	err = tx.QueryRow(ctx, `SELECT quarantine_key,content_type,byte_size,sensitivity,expires_at>clock_timestamp(),attached_id IS NOT NULL
        FROM public.media_upload_sessions WHERE id=$1 AND case_id=$2 AND owner_id=$3 FOR UPDATE`, id, b.caseID, owner).
		Scan(&b.raw, &b.mime, &b.size, &b.sensitivity, &live, &attached)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `SELECT id,processing_state,moderation_state,sensitivity FROM public.case_media WHERE upload_id=$1 FOR UPDATE`, id).
		Scan(&b.state.ID, &b.state.ProcessingState, &b.state.ModerationState, &b.state.Sensitivity)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if attached && !b.state.ID.Valid {
		return missing
	}
	if b.state.ProcessingState == "deleted" || b.state.ModerationState == "blocked" {
		return missing
	}
	var other bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.media_completion_keys WHERE owner_id=$1 AND key_digest=$2
        AND upload_id<>$3 AND expires_at>clock_timestamp())`, owner, k, id).Scan(&other); err != nil {
		return err
	}
	if other {
		return reused
	}
	if b.state.ID.Valid {
		return nil
	}
	if !active {
		return missing
	}
	if !live {
		return expired
	}
	return nil
}

func (s *service) recordKey(ctx context.Context, tx pgx.Tx, owner, id pgtype.UUID, key []byte) error {
	var recorded bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.media_completion_keys WHERE owner_id=$1
        AND key_digest=$2 AND upload_id=$3 AND expires_at>clock_timestamp())`, owner, key, id).Scan(&recorded); err != nil {
		return err
	}
	if recorded {
		return nil
	}
	if err := s.rate(ctx, tx, owner, "completion-key", 30); err != nil {
		return err
	}

	_, err := tx.Exec(ctx, `INSERT INTO public.media_completion_keys(owner_id,key_digest,upload_id) VALUES($1,$2,$3)
        ON CONFLICT(owner_id,key_digest) DO UPDATE SET upload_id=excluded.upload_id,expires_at=excluded.expires_at
        WHERE media_completion_keys.expires_at<=clock_timestamp()`, owner, key, id)
	return err
}

func stageObject(ctx context.Context, tx pgx.Tx, key string, owner, caseID pgtype.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO public.media_object_cleanup(object_key,delete_after,write_until,owner_id,case_id)
        VALUES($1,clock_timestamp()+interval '5 minutes',clock_timestamp()+interval '5 minutes',$2,$3)`, key, owner, caseID)
	return err
}

// A zero lifetime keeps the derivative until the owning media is removed.
func retainObject(ctx context.Context, tx pgx.Tx, key string, lifetime time.Duration) error {
	tag, err := tx.Exec(ctx, `UPDATE public.media_object_cleanup SET delete_after=coalesce(
        clock_timestamp()+make_interval(secs=>NULLIF($2::integer,0)), 'infinity'::timestamptz)
        WHERE object_key=$1 AND cleanup_token IS NULL AND write_until>clock_timestamp()`, key, int(lifetime/time.Second))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("private object staging deadline passed")
	}
	return nil
}
