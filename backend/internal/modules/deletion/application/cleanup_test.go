package application

import (
	"context"
	"errors"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type cleanup struct {
	erased, pending, unmarked, active bool
	target                            value.ID
	readErr                           error
	calls                             string
}

func (s *cleanup) TargetCase() value.ID { return s.target }
func (s *cleanup) LockMarkedCase(context.Context, value.ID) (bool, error) {
	return !s.unmarked, s.readErr
}
func (s *cleanup) LockInactiveAccount(context.Context) (bool, error) { return !s.active, nil }
func (s *cleanup) NextAuthoredCase(context.Context) (value.ID, bool, error) {
	return value.ID{Valid: !s.erased}, !s.unmarked, s.readErr
}

func (s *cleanup) EraseCase(context.Context, value.ID) error { s.calls += "case "; return nil }
func (s *cleanup) EraseAccount(context.Context) error        { s.calls += "account "; return nil }

func (s *cleanup) Continue(context.Context) error        { s.calls += "continue"; return nil }
func (s *cleanup) ExpediteObjects(context.Context) error { s.calls += "queue "; return nil }
func (s *cleanup) PendingObjects(context.Context) (bool, error) {
	s.calls += "check "
	return s.pending, nil
}

func (s *cleanup) AwaitObjects(context.Context) error { s.calls += "wait"; return nil }
func (s *cleanup) Complete(context.Context) error     { s.calls += "complete"; return nil }
func TestCleanupResumesWithoutEarlyCompletion(t *testing.T) {
	for _, tc := range []struct {
		resume, erased, pending bool
		want                    string
	}{
		{false, false, false, "case continue"},
		{false, true, true, "account queue check wait"},
		{true, true, true, "check wait"},
		{true, true, false, "check complete"},
	} {
		s := &cleanup{erased: tc.erased, pending: tc.pending}
		if err := Advance(t.Context(), s, tc.resume); err != nil || s.calls != tc.want {
			t.Errorf("got %q, want %q", s.calls, tc.want)
		}
	}
}

func TestCleanupAuthorization(t *testing.T) {
	id := value.ID{Valid: true}
	for _, s := range []cleanup{{target: id, unmarked: true}, {active: true}, {unmarked: true}} {
		if err := Advance(t.Context(), &s, false); err != contract.ErrNotDeletable || s.calls != "" {
			t.Fatal("erased data without an authorized marker", err, s.calls)
		}
	}
	failure := errors.New("read failed")
	s := cleanup{readErr: failure}
	if err := Advance(t.Context(), &s, false); err != failure || s.calls != "" {
		t.Fatal("failed case lookup completed the account", err, s.calls)
	}
	s = cleanup{target: id}
	if err := Advance(t.Context(), &s, false); err != nil || s.calls != "case queue check complete" {
		t.Fatal("case cleanup failed", err, s.calls)
	}
}
