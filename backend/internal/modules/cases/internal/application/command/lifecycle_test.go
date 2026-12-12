package command

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type transitions struct {
	milestones
	reviews           []string
	closures          []domain.Closure
	touched, reopened int
}

func (s *transitions) QueueReview(_ context.Context, _ int64, kind, _, _ string) (value.ID, error) {
	s.reviews = append(s.reviews, kind)
	return grantID, nil
}

func (s *transitions) Close(_ context.Context, c domain.Closure, _ value.ID) error {
	s.closures = append(s.closures, c)
	return nil
}

func (s *transitions) TouchMergeTarget(context.Context, string) error { s.touched++; return nil }
func (s *transitions) Reopen(context.Context) error                   { s.reopened++; return nil }
func (s *coordination) Transition(value.ID, value.ID, value.ID, time.Time) Transition {
	return &s.transition
}

func (s *coordination) Grant(context.Context, value.ID, value.ID) (model.Grant, error) {
	return s.grant, nil
}

func (s *coordination) LifecycleReceipt(context.Context, Request) (*LifecycleRecord, error) {
	return s.lifecycle, nil
}

func (s *coordination) SaveLifecycle(_ context.Context, _ Request, r LifecycleRecord, _ time.Time) error {
	s.lifecycle = &r
	return nil
}

func (s *coordination) Former(context.Context, value.ID, query.Window) ([]model.Former, error) {
	return s.previous, nil
}

func (s *coordination) Review(context.Context, value.ID, value.ID, value.ID) (model.ReviewReceipt, error) {
	return model.ReviewReceipt{ID: grantID}, nil
}

func TestLifecycle(t *testing.T) {
	s := &coordination{current: Locked{Status: "accepted", Version: 4}}
	use := Lifecycle{Work: work[LifecycleStore](s), ReportsEnabled: true, Digest: digest}
	input := LifecycleInput{CaseID: caseID, Event: "arrived", Outcome: "handed_over", Note: "DEMO", Reason: "mistake"}
	run := func(op string, want error) any {
		t.Helper()
		got, err := use.Execute(t.Context(), credentials, Expected{Version: 4}, op, "key", input)
		if err != want {
			t.Fatalf("%s got %v want %v", op, err, want)
		}
		return got
	}
	run(Progress, contract.ErrAssignmentDenied)
	s.grant.AssignmentID = grantID
	run(Progress, nil)
	run(Progress, nil)
	if len(s.transition.changes) != 1 {
		t.Fatal("repeated milestone")
	}
	s.lifecycle = nil
	s.viewErr = contract.ErrNotFound
	s.previous = []model.Former{{AssignmentID: grantID, Case: model.ClosedCase{ID: caseID}}}
	if _, ok := run(Complete, nil).(model.ClosedCase); !ok {
		t.Fatal("unsafe completion projection")
	}
	s.previous = nil
	run(Complete, contract.ErrNotFound)
	if len(s.transition.closures) != 1 {
		t.Fatal("closed twice")
	}
	s.lifecycle = nil
	s.grant = model.Grant{Reporter: true}
	s.viewErr = nil
	if _, ok := run(Cancel, nil).(model.ReviewReceipt); !ok {
		t.Fatal("assigned reporter closed case")
	}
	s.lifecycle = nil
	s.current.Status = "open"
	run(Cancel, nil)
	s.lifecycle = nil
	s.current.Status = "cancelled"
	run(ReopenRequest, nil)
	if len(s.transition.closures) != 2 || !slices.Equal(s.transition.reviews, []string{"cancel_requested", "reopen_requested"}) {
		t.Fatal("review decisions")
	}
}

func TestStaffLifecycle(t *testing.T) {
	s := new(coordination)
	use := Staff{Store: s}
	input := contract.StaffLifecycle{Source: contract.LockedCase{Status: "open", Version: 2, ExpectedVersion: 2}, Target: contract.LockedCase{Status: "open", Version: 4, ExpectedVersion: 3}, Action: "merge"}
	if err := use.Transition(t.Context(), input); err != contract.ErrVersionConflict || len(s.transition.closures) != 0 {
		t.Fatal("stale merge", err)
	}
	input.Target.ExpectedVersion = 4
	if err := use.Transition(t.Context(), input); err != nil || s.transition.touched != 1 || len(s.transition.closures) != 1 {
		t.Fatal("merge must update both cases", err)
	}
	input.Source.Status = "cancelled"
	input.Action = "reopen"
	if err := use.Transition(t.Context(), input); err != nil || s.transition.reopened != 1 {
		t.Fatal("reopen", err)
	}
	input.Source.Status = "accepted"
	s.active.ID = grantID
	input.Action = "release"
	if err := use.Transition(t.Context(), input); err != nil || len(s.released) != 1 {
		t.Fatal("release", err)
	}
}
