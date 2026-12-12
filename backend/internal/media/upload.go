package media

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/media/internal/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type upload struct {
	id, caseID             pgtype.UUID
	raw, mime, sensitivity string
	size                   int64
	expires                time.Time
}

func (s *Service) authorized(ctx context.Context, credentials identity.Credentials, run func(pgx.Tx, pgtype.UUID) error) error {
	return s.withSession(ctx, credentials, func(tx pgx.Tx, actor, _ pgtype.UUID) error { return run(tx, actor) })
}

func (s *Service) withSession(ctx context.Context, credentials identity.Credentials, run func(pgx.Tx, pgtype.UUID, pgtype.UUID) error) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = postgres.SetMediaTimeout(ctx, tx); err != nil {
		return err
	}
	session, err := s.auth(tx).Session(ctx, credentials)
	owner, family := pgtype.UUID(session.Account), pgtype.UUID(session.Family)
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
	err := postgres.LockReporterCase(ctx, tx, id, owner).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, missing
	}
	return active, err
}

func checkQuota(ctx context.Context, tx pgx.Tx, caseID pgtype.UUID, extraCount int, extraBytes int64) error {
	var count int
	var size int64
	err := postgres.CheckQuota(ctx, tx, caseID).Scan(&count, &size)
	if err != nil {
		return err
	}
	if count+extraCount > 3 || size+extraBytes > 3*maxUploadBytes {
		return quota
	}
	return nil
}

// ActiveAccountInTx serializes this owner's upload counters across all cases.
func (s *Service) rate(ctx context.Context, tx pgx.Tx, owner pgtype.UUID, operation string, limit int) error {
	scope := s.digest("media-rate-"+operation, owner.Bytes[:])
	var count int
	if err := postgres.CountRateEvents(ctx, tx, scope).Scan(&count); err != nil {
		return err
	}
	if count >= limit {
		return slowDown
	}
	_, err := postgres.ReserveRate(ctx, tx, scope)
	return err
}

func (s *Service) reserve(ctx context.Context, credentials identity.Credentials, caseID pgtype.UUID, key string, cmd command) (u upload, err error) {
	keyHash := s.digest("media-create-key", []byte(key))
	body, _ := json.Marshal(cmd)
	digest := s.digest("media-create-command", append(caseID.Bytes[:16:16], body...))
	err = s.authorized(ctx, credentials, func(tx pgx.Tx, owner pgtype.UUID) error {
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
		err = postgres.ReadUpload(ctx, tx, owner, keyHash).Scan(&u.id, &u.raw, &u.expires, &stored, &live)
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
		err = postgres.InsertUpload(ctx, tx, postgres.InsertUploadParams{
			CaseID:           caseID,
			Owner:            owner,
			KeyHash:          keyHash,
			Digest:           digest,
			ContentType:      cmd.ContentType,
			ByteSize:         cmd.ByteSize,
			Sensitivity:      cmd.Sensitivity,
			SuspectedCruelty: cmd.SuspectedCruelty,
			Raw:              u.raw,
		}).Scan(&u.id, &u.expires)
		if err != nil {
			return err
		}
		_, err = postgres.ScheduleCleanup(ctx, tx, u.raw, u.expires, owner, caseID)
		return err
	})
	return
}

type completion struct {
	upload
	snapshot string
	state    State
}

func (s *Service) bind(ctx context.Context, credentials identity.Credentials, id pgtype.UUID, key string) (State, error) {
	k := s.digest("media-complete-key", []byte(key))
	b := completion{snapshot: "accepted/" + newID().String()}
	err := s.authorized(ctx, credentials, func(tx pgx.Tx, owner pgtype.UUID) error {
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
	err = s.authorized(ctx, credentials, func(tx pgx.Tx, owner pgtype.UUID) error {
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
			err := postgres.CreateMedia(ctx, tx, postgres.CreateMediaParams{
				ID:          id,
				CaseID:      b.caseID,
				Owner:       owner,
				Snapshot:    b.snapshot,
				Sensitivity: b.sensitivity,
			}).
				Scan(&b.state.ID, &b.state.ProcessingState, &b.state.ModerationState, &b.state.Sensitivity)
			if err != nil {
				return err
			}
			if _, err = postgres.FinalizeUpload(ctx, tx, id, b.state.ID); err != nil {
				return err
			}
		}
		return s.recordKey(ctx, tx, owner, id, k)
	})
	return b.state, err
}

func (b *completion) inspect(ctx context.Context, tx pgx.Tx, id, owner pgtype.UUID, k []byte) error {
	err := postgres.LockUpload(ctx, tx, id, owner).Scan(&b.caseID)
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
	err = postgres.ReadCompletion(ctx, tx, id, b.caseID, owner).
		Scan(&b.raw, &b.mime, &b.size, &b.sensitivity, &live, &attached)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	if err != nil {
		return err
	}
	err = postgres.CompletedMedia(ctx, tx, id).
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
	if err = postgres.ReadCompletionKey(ctx, tx, owner, k, id).Scan(&other); err != nil {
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

func (s *Service) recordKey(ctx context.Context, tx pgx.Tx, owner, id pgtype.UUID, key []byte) error {
	var recorded bool
	if err := postgres.ExistingKey(ctx, tx, owner, key, id).Scan(&recorded); err != nil {
		return err
	}
	if recorded {
		return nil
	}
	if err := s.rate(ctx, tx, owner, "completion-key", 30); err != nil {
		return err
	}

	_, err := postgres.RecordCompletionKey(ctx, tx, owner, key, id)
	return err
}

func stageObject(ctx context.Context, tx pgx.Tx, key string, owner, caseID pgtype.UUID) error {
	_, err := postgres.StageObject(ctx, tx, key, owner, caseID)
	return err
}

// A zero lifetime keeps the derivative until the owning media is removed.
func retainObject(ctx context.Context, tx pgx.Tx, key string, lifetime time.Duration) error {
	tag, err := postgres.RetainObject(ctx, tx, key, int(lifetime/time.Second))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("private object staging deadline passed")
	}
	return nil
}
