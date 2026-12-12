package command

import (
	"context"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type follows struct {
	accountStore
	receipt                        *FollowRecord
	follow, observe, remove, views int
}

func (s *follows) RemoveFollow(context.Context, value.ID, value.ID) error { s.remove++; return nil }
func (s *follows) FollowStatus(context.Context, value.ID) (string, error) { return "open", nil }
func (s *follows) FollowReceipt(context.Context, Request) (*FollowRecord, error) {
	return s.receipt, nil
}

func (s *follows) Witness(context.Context, value.ID, value.ID, value.ID) (WitnessReceipt, error) {
	s.views++
	return WitnessReceipt{ID: grantID}, nil
}

func (s *follows) Observe(context.Context, value.ID, value.ID, Observation, time.Time) (WitnessReceipt, error) {
	s.observe++
	return WitnessReceipt{ID: grantID}, nil
}

func (s *follows) SaveFollow(_ context.Context, _ Request, r FollowRecord, _ string, _ time.Time) error {
	s.receipt = &r
	s.follow++
	return nil
}

func TestFollowAndObserve(t *testing.T) {
	s := new(follows)
	use := FollowUp{Work: work[FollowStore](s), Digest: digest}
	run := func(obs *Observation, remove bool, want error) {
		t.Helper()
		got, err := use.Execute(t.Context(), credentials, caseID, "key", obs, remove)
		if err != want || (err == nil && obs != nil && got.ID != grantID) {
			t.Fatalf("follow-up result %v", err)
		}
	}
	run(nil, false, nil)
	run(nil, true, nil)
	run(nil, false, nil)
	if s.follow != 1 || s.remove != 1 {
		t.Fatal("replayed follow undid removal")
	}
	s.receipt = nil
	item := &Observation{ObservedAt: instant}
	run(item, false, contract.ErrReadOnly)
	use.ReportsEnabled = true
	run(item, false, nil)
	run(item, false, nil)
	item.ObservedAt = instant.Add(-time.Minute)
	run(item, false, contract.ErrKeyReused)
	if s.observe != 1 || s.views != 1 || s.follow != 2 {
		t.Fatal("observation was not idempotent")
	}
}
