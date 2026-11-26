package deletion

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const journalVersion = 1

type JournalRecord struct {
	Version int         `json:"version"`
	ID      pgtype.UUID `json:"id"`
	Kind    string      `json:"kind"`
	Target  pgtype.UUID `json:"target_id"`
	Job     pgtype.UUID `json:"job_id"`
	At      time.Time   `json:"recorded_at"`
}

type Journal struct {
	root          string
	cipher        cipher.AEAD
	checkpointKey [32]byte
}

func OpenJournal(root string, key [32]byte) (*Journal, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("journal path must be absolute")
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("journal directory is unavailable or accessible to other users")
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	sealed, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Journal{root: root, cipher: sealed, checkpointKey: deriveCheckpointKey(key)}, nil
}

func (r JournalRecord) valid() bool {
	if r.Version != journalVersion || !r.ID.Valid || !r.Target.Valid || r.At.IsZero() {
		return false
	}
	switch r.Kind {
	case "delete_account", "delete_case":
		return r.Job.Valid
	case "revoke_mobile_family", "revoke_staff_session", "revoke_staff_grant", "disable_push_device", "remove_regional_contact":
		return !r.Job.Valid
	default:
		return false
	}
}

// Write creates an authenticated immutable journal record. A retry must match
// the same record. The file and directory are synced before a request succeeds.
func (j *Journal) Write(r JournalRecord) error {
	if j == nil || !r.valid() {
		return errors.New("deletion journal unavailable or invalid")
	}
	name := r.ID.String() + ".record"
	final := filepath.Join(j.root, name)
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	staging, err := os.CreateTemp(j.root, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(staging.Name())
	if _, err = staging.Write(j.cipher.Seal(nil, nil, body, []byte(name))); err != nil {
		staging.Close()
		return err
	}
	if err = staging.Sync(); err != nil {
		staging.Close()
		return err
	}
	if err = staging.Close(); err != nil {
		return err
	}
	if err = os.Link(staging.Name(), final); errors.Is(err, os.ErrExist) {
		prior, readErr := j.readRecord(name)
		if readErr != nil {
			return readErr
		}
		previousBody, encodeErr := json.Marshal(prior)
		if encodeErr != nil || !bytes.Equal(previousBody, body) {
			return errors.New("deletion journal record differs")
		}
	} else if err != nil {
		return err
	}
	dir, err := os.Open(j.root)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (j *Journal) readRecord(name string) (JournalRecord, error) {
	var r JournalRecord
	if len(name) != 43 || !strings.HasSuffix(name, ".record") {
		return r, errors.New("unsupported deletion journal entry")
	}
	file, err := os.Open(filepath.Join(j.root, name))
	if err != nil {
		return r, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil || len(raw) > 4096 {
		return r, errors.New("invalid deletion journal size")
	}
	body, err := j.cipher.Open(nil, nil, raw, []byte(name))
	if err != nil || json.Unmarshal(body, &r) != nil || !r.valid() || r.ID.String()+".record" != name {
		return r, errors.New("could not authenticate deletion journal entry")
	}
	return r, nil
}

// Records authenticates every entry before the caller starts applying changes.
func (j *Journal) Records() ([]JournalRecord, error) {
	if j == nil {
		return nil, errors.New("deletion journal unavailable")
	}
	files, err := os.ReadDir(j.root)
	if err != nil {
		return nil, err
	}
	var batch []JournalRecord
	for _, file := range files {
		if strings.HasPrefix(file.Name(), ".pending-") {
			continue
		}
		if !file.Type().IsRegular() {
			return nil, fmt.Errorf("unexpected deletion journal file type: %s", file.Type())
		}
		record, err := j.readRecord(file.Name())
		if err != nil {
			return nil, err
		}
		batch = append(batch, record)
	}
	slices.SortFunc(batch, func(a, b JournalRecord) int {
		if order := a.At.Compare(b.At); order != 0 {
			return order
		}
		return slices.Compare(a.ID.Bytes[:], b.ID.Bytes[:])
	})
	return batch, nil
}
