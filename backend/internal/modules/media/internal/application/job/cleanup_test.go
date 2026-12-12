package job

import (
	"context"
	"errors"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type sweep struct {
	calls   string
	failure error
}

func (s *sweep) ClaimCleanup(context.Context, value.ID) (string, bool, error) {
	s.calls += "claim "
	return "staged", true, nil
}

func (s *sweep) Release(context.Context, string, value.ID) error { s.calls += "release "; return nil }
func (s *sweep) Grants(context.Context) error                    { s.calls += "mobile "; return nil }
func (s *sweep) StaffGrants(context.Context) error               { s.calls += "staff "; return nil }
func (s *sweep) Keys(context.Context) error                      { s.calls += "keys "; return s.failure }
func (s *sweep) Uploads(context.Context) error                   { s.calls += "uploads "; return nil }
func (s *sweep) Media(context.Context) error                     { s.calls += "media "; return nil }
func TestCleanup(t *testing.T) {
	r := &sweep{failure: errors.New("busy")}
	s := Cleanup{Queue: r, NewID: func() value.ID { return value.ID{Valid: true} }, Delete: func(context.Context, string) error { r.calls += "delete "; return r.failure }}
	if ok, err := s.Next(t.Context()); !ok || !errors.Is(err, r.failure) || r.calls != "claim delete " {
		t.Fatal("failed delete released intent")
	}
	r.calls = ""
	r.failure = contract.ErrObjectMissing
	if ok, err := s.Next(t.Context()); !ok || err != nil || r.calls != "claim delete release " {
		t.Fatal("missing object not idempotent")
	}
}

func TestPrune(t *testing.T) {
	r := &sweep{failure: errors.New("busy")}
	if err := Prune(t.Context(), r); !errors.Is(err, r.failure) || r.calls != "mobile staff keys " {
		t.Fatal("ignored pruning error")
	}
	r.calls = ""
	r.failure = nil
	if err := Prune(t.Context(), r); err != nil || r.calls != "mobile staff keys uploads media " {
		t.Fatal("incomplete retention sweep")
	}
}
