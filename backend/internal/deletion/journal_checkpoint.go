package deletion

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const checkpointVersion = 1

type journalCheckpoint struct {
	Version int       `json:"version"`
	At      time.Time `json:"sealed_at"`
	Count   int       `json:"records"`
	Digest  string    `json:"journal_sha256"`
}

type signedCheckpoint struct {
	Checkpoint journalCheckpoint `json:"checkpoint"`
	MAC        string            `json:"mac"`
}

func deriveCheckpointKey(key [32]byte) [32]byte {
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte("animal-sos/deletion/journal-checkpoint-key/v1"))
	return [32]byte(mac.Sum(nil))
}

// SealCheckpoint captures a final cutoff after callers stop writers. It mirrors
// remaining database events and checks the independent journal against the source.
func (s *Service) SealCheckpoint(ctx context.Context) ([]byte, error) {
	for {
		count, err := s.FlushJournal(ctx)
		if err != nil {
			return nil, err
		}
		if count == 0 {
			break
		}
	}
	var result []byte
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "LOCK TABLE public.privacy_journal_entries IN SHARE MODE"); err != nil {
			return err
		}
		records, err := s.journal.Records()
		if err != nil {
			return err
		}
		if err := verifySourceJournal(ctx, tx, records); err != nil {
			return err
		}
		var at time.Time
		if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&at); err != nil {
			return err
		}
		digest, err := journalDigest(records)
		if err != nil {
			return err
		}
		cut := journalCheckpoint{Version: checkpointVersion, At: at.UTC(), Count: len(records), Digest: digest}
		mac, err := s.journal.checkpointMAC(cut)
		if err != nil {
			return err
		}
		result, err = json.Marshal(signedCheckpoint{Checkpoint: cut, MAC: hex.EncodeToString(mac)})
		return err
	})
	return result, err
}

func verifySourceJournal(ctx context.Context, tx pgx.Tx, records []JournalRecord) error {
	var missingJob bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM public.deletion_jobs j
		LEFT JOIN public.privacy_journal_entries p ON p.job_id=j.id
			AND p.target_id=coalesce(j.account_id,j.case_id)
			AND p.kind=CASE WHEN j.account_id IS NOT NULL THEN 'delete_account' ELSE 'delete_case' END
			AND p.recorded_at=j.requested_at
		WHERE p.id IS NULL
	)`).Scan(&missingJob)
	if err != nil {
		return err
	}
	if missingJob {
		return errors.New("source deletion request has no matching journal record")
	}
	byID := make(map[pgtype.UUID]JournalRecord, len(records))
	type targetKey struct {
		kind string
		id   pgtype.UUID
	}
	targets := make(map[targetKey]bool, len(records))
	jobs := make(map[pgtype.UUID]bool)
	for _, record := range records {
		target := targetKey{kind: record.Kind, id: record.Target}
		if targets[target] || (record.Job.Valid && jobs[record.Job]) {
			return errors.New("journal contains conflicting records")
		}
		targets[target] = true
		if record.Job.Valid {
			jobs[record.Job] = true
		}
		byID[record.ID] = record
	}
	rows, err := tx.Query(ctx, `SELECT id,kind,target_id,job_id,recorded_at,mirrored_at IS NOT NULL
		FROM public.privacy_journal_entries`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var record JournalRecord
		var mirrored bool
		if err := rows.Scan(&record.ID, &record.Kind, &record.Target, &record.Job, &record.At, &mirrored); err != nil {
			return err
		}
		saved, ok := byID[record.ID]
		if !mirrored || !ok || saved.Kind != record.Kind || saved.Target != record.Target || saved.Job != record.Job || !saved.At.Equal(record.At) {
			return errors.New("source database and independent journal disagree")
		}
	}
	return rows.Err()
}

// ReplayCheckpoint authenticates both the agreed cutoff and the entire journal
// set before starting the recovery transaction. The expected digest is kept
// independently of the copied backup and checkpoint.
func (s *Service) ReplayCheckpoint(ctx context.Context, raw []byte, expectedDigest string) error {
	if s.journal == nil {
		return errors.New("deletion journal unavailable")
	}
	if !matchesDigest(raw, expectedDigest) {
		return errors.New("journal checkpoint does not match the selected cutoff")
	}
	var sealed signedCheckpoint
	if err := json.Unmarshal(raw, &sealed); err != nil || sealed.Checkpoint.Version != checkpointVersion || sealed.Checkpoint.At.IsZero() {
		return errors.New("invalid journal checkpoint")
	}
	want, err := s.journal.checkpointMAC(sealed.Checkpoint)
	if err != nil {
		return err
	}
	got, err := hex.DecodeString(sealed.MAC)
	if err != nil || !hmac.Equal(want, got) {
		return errors.New("journal checkpoint failed authentication")
	}
	records, err := s.journal.Records()
	if err != nil {
		return err
	}
	digest, err := journalDigest(records)
	if err != nil {
		return err
	}
	if sealed.Checkpoint.Count != len(records) || sealed.Checkpoint.Digest != digest {
		return errors.New("independent journal is incomplete or differs from the checkpoint")
	}
	return s.replayRecords(ctx, records)
}

func (j *Journal) checkpointMAC(cut journalCheckpoint) ([]byte, error) {
	body, err := json.Marshal(cut)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, j.checkpointKey[:])
	mac.Write(body)
	return mac.Sum(nil), nil
}

func journalDigest(records []JournalRecord) (string, error) {
	body, err := json.Marshal(records)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:]), nil
}

func matchesDigest(body []byte, digest string) bool {
	expected, err := hex.DecodeString(digest)
	actual := sha256.Sum256(body)
	return err == nil && hmac.Equal(actual[:], expected)
}
