package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type archiveFixture struct {
	MirrorStore
	ReplayStore
	Archive
	record   domain.Record
	calls    string
	mirrored bool
	writeErr error
}

func (f *archiveFixture) Records() ([]domain.Record, error) { return []domain.Record{f.record}, nil }
func (f *archiveFixture) Sign(b []byte) []byte              { h := sha256.Sum256(b); return h[:] }
func (f *archiveFixture) Pending(context.Context, int) ([]domain.Record, error) {
	if f.mirrored {
		return nil, nil
	}
	return f.Records()
}

func (f *archiveFixture) Write(domain.Record) error { f.calls += "write "; return f.writeErr }
func (f *archiveFixture) Acknowledge(context.Context, value.ID) error {
	f.mirrored = true
	f.calls += "ack "
	return nil
}

func (f *archiveFixture) Lock(context.Context) error               { f.calls += "lock "; return nil }
func (f *archiveFixture) Time(context.Context) (time.Time, error)  { return time.Unix(10, 0), nil }
func (f *archiveFixture) MissingJob(context.Context) (bool, error) { return false, nil }
func (f *archiveFixture) Entries(context.Context) ([]Entry, error) {
	return []Entry{{Record: f.record, Mirrored: f.mirrored}}, nil
}

func (f *archiveFixture) Prepare(context.Context, []domain.Record) error {
	f.calls += "prepare "
	return nil
}

func (f *archiveFixture) RevokeFamily(context.Context, value.ID, time.Time) error {
	f.calls += "revoke "
	return nil
}

func (f *archiveFixture) Exists(context.Context, value.ID, string) (bool, error) {
	f.calls += "absent "
	return false, nil
}

func TestFlushJournal(t *testing.T) {
	failure := errors.New("write failed")
	f := &archiveFixture{writeErr: failure}
	s := Maintenance{Journal: f, Mirror: func(ctx context.Context, apply func(context.Context, MirrorStore) error) error { return apply(ctx, f) }}
	if n, err := s.FlushJournal(t.Context()); err != failure || n != 0 || f.mirrored || f.calls != "write " {
		t.Fatal("failed write acknowledged", n, err, f.calls)
	}
	f.writeErr = nil
	for _, want := range []int{1, 0} {
		if n, err := s.FlushJournal(t.Context()); err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	if f.calls != "write write ack " {
		t.Fatal("duplicate acknowledgment", f.calls)
	}
}

func TestPrivacyRecovery(t *testing.T) {
	ctx := t.Context()
	f := &archiveFixture{record: domain.Record{Kind: "revoke_mobile_family", At: time.Unix(1, 0)}}
	s := Maintenance{Journal: f,
		Mirror:  func(ctx context.Context, apply func(context.Context, MirrorStore) error) error { return apply(ctx, f) },
		Recover: func(ctx context.Context, apply func(context.Context, ReplayStore) error) error { return apply(ctx, f) }}
	cut, err := s.SealCheckpoint(ctx)
	if err != nil || f.calls != "write ack lock " {
		t.Fatal(err, f.calls)
	}
	h := sha256.Sum256(cut)
	sum := hex.EncodeToString(h[:])
	f.calls = ""
	if err = s.ReplayCheckpoint(ctx, cut, sum); err != nil || f.calls != "prepare revoke " {
		t.Fatal(err, f.calls)
	}
	f.calls = ""
	f.record.Kind = "delete_account"
	if err = s.ReplayCheckpoint(ctx, cut, sum); err == nil || f.calls != "" {
		t.Fatal("changed journal accepted")
	}
	if err = s.ReplayJournal(ctx); err != nil || f.calls != "prepare absent " {
		t.Fatal(err, f.calls)
	}
}

type queuedCleanup struct {
	cleanup
	cases int
}

func (q *queuedCleanup) Attempt(ctx context.Context, apply func(context.Context, CleanupStore, bool) error) (bool, error) {
	return true, apply(ctx, &q.cleanup, false)
}

func (q *queuedCleanup) PruneAudit(context.Context) error        { q.calls += "audit "; return nil }
func (q *queuedCleanup) PruneCase(context.Context) (bool, error) { q.cases++; return true, nil }
func TestCleanupWorker(t *testing.T) {
	q := &queuedCleanup{cleanup: cleanup{erased: true, pending: true}}
	s := Worker{Queue: q}
	if found, err := s.ProcessCleanup(t.Context()); err != nil || !found || q.calls != "account queue check wait" {
		t.Fatal(err, q.calls)
	}
	if err := s.PruneRetention(t.Context()); err != nil || q.cases != 16 || !strings.HasSuffix(q.calls, "audit ") {
		t.Fatal(err, q.cases)
	}
}
