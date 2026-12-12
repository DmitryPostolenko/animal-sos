package application

import (
	"context"
	"testing"
)

type cleanup struct {
	erased, pending bool
	calls           string
}

func (s *cleanup) Erase(context.Context) (bool, error)   { s.calls += "erase "; return s.erased, nil }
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
		{false, false, false, "erase continue"}, {false, true, true, "erase queue check wait"}, {true, true, true, "check wait"}, {true, true, false, "check complete"},
	} {
		s := &cleanup{erased: tc.erased, pending: tc.pending}
		if err := Advance(t.Context(), s, tc.resume); err != nil || s.calls != tc.want {
			t.Errorf("got %q, want %q", s.calls, tc.want)
		}
	}
}
