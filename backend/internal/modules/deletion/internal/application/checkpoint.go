package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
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

// SealCheckpoint captures a final cutoff after callers stop writers. It mirrors
// remaining database events and checks the independent journal against the source.
func (s Maintenance) SealCheckpoint(ctx context.Context) ([]byte, error) {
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
	err := s.Mirror(ctx, func(ctx context.Context, tx MirrorStore) error {
		if err := tx.Lock(ctx); err != nil {
			return err
		}
		records, err := s.Journal.Records()
		if err != nil {
			return err
		}
		if err := verifySourceJournal(ctx, tx, records); err != nil {
			return err
		}
		at, err := tx.Time(ctx)
		if err != nil {
			return err
		}
		digest, err := journalDigest(records)
		if err != nil {
			return err
		}
		cut := journalCheckpoint{Version: checkpointVersion, At: at.UTC(), Count: len(records), Digest: digest}
		mac, err := s.checkpointMAC(cut)
		if err != nil {
			return err
		}
		result, err = json.Marshal(signedCheckpoint{Checkpoint: cut, MAC: hex.EncodeToString(mac)})
		return err
	})
	return result, err
}

func verifySourceJournal(ctx context.Context, tx MirrorStore, records []domain.Record) error {
	missingJob, err := tx.MissingJob(ctx)
	if err != nil {
		return err
	}
	if missingJob {
		return errors.New("source deletion request has no matching journal record")
	}
	byID := make(map[value.ID]domain.Record, len(records))
	type targetKey struct {
		kind string
		id   value.ID
	}
	targets := make(map[targetKey]bool, len(records))
	jobs := make(map[value.ID]bool)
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
	entries, err := tx.Entries(ctx)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		record, mirrored := entry.Record, entry.Mirrored
		saved, ok := byID[record.ID]
		if !mirrored || !ok || saved.Kind != record.Kind || saved.Target != record.Target || saved.Job != record.Job || !saved.At.Equal(record.At) {
			return errors.New("source database and independent journal disagree")
		}
	}
	return nil
}

// ReplayCheckpoint authenticates both the agreed cutoff and the entire journal
// set before starting the recovery transaction. The expected digest is kept
// independently of the copied backup and checkpoint.
func (s Maintenance) ReplayCheckpoint(ctx context.Context, raw []byte, expectedDigest string) error {
	if s.Journal == nil {
		return errors.New("deletion journal unavailable")
	}
	if !matchesDigest(raw, expectedDigest) {
		return errors.New("journal checkpoint does not match the selected cutoff")
	}
	var sealed signedCheckpoint
	if err := json.Unmarshal(raw, &sealed); err != nil || sealed.Checkpoint.Version != checkpointVersion || sealed.Checkpoint.At.IsZero() {
		return errors.New("invalid journal checkpoint")
	}
	want, err := s.checkpointMAC(sealed.Checkpoint)
	if err != nil {
		return err
	}
	got, err := hex.DecodeString(sealed.MAC)
	if err != nil || !hmac.Equal(want, got) {
		return errors.New("journal checkpoint failed authentication")
	}
	records, err := s.Journal.Records()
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

func journalDigest(records []domain.Record) (string, error) {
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

func (s Maintenance) checkpointMAC(cut journalCheckpoint) ([]byte, error) {
	body, err := json.Marshal(cut)
	if err != nil {
		return nil, err
	}
	return s.Journal.Sign(body), nil
}
