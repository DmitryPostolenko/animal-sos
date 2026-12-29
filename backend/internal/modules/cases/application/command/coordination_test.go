package command

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type awards struct {
	assignments
	released []domain.Release
}

func (s *awards) Release(_ context.Context, _, _ domain.ID, change domain.Release) error {
	s.released = append(s.released, change)
	return nil
}

type coordination struct {
	accountStore
	locks      []string
	current    Locked
	awards     awards
	receipt    *AssignmentRecord
	grant      model.Grant
	transition transitions
	lifecycle  *LifecycleRecord
	active     ContactGrant
	previous   []model.Former
	released   []domain.Release
}

func (s *coordination) LockProfile(context.Context, value.ID) error {
	s.locks = append(s.locks, "profile")
	return nil
}

func (s *coordination) LockPair(context.Context, value.ID, value.ID) error {
	s.locks = append(s.locks, "pair")
	return nil
}

func (s *coordination) LockCase(context.Context, value.ID, bool) (Locked, error) {
	s.locks = append(s.locks, "case")
	return s.current, nil
}

func (s *coordination) Assignments(value.ID, time.Time) Awards { return &s.awards }
func (s *coordination) AssignmentReceipt(context.Context, Request) (*AssignmentRecord, error) {
	return s.receipt, nil
}

func (s *coordination) SaveAssignment(_ context.Context, _ Request, r AssignmentRecord, _ time.Time) error {
	s.receipt = &r
	return nil
}

func (s *coordination) Active(context.Context, value.ID) (ContactGrant, error) { return s.active, nil }
func (s *coordination) ReleaseLocked(_ context.Context, _, _, _ value.ID, change domain.Release, _ time.Time) error {
	s.released = append(s.released, change)
	return nil
}

func (s *coordination) AssignedCases(context.Context, value.ID) ([]value.ID, error) {
	s.locks = append(s.locks, "assigned")
	return []value.ID{caseID}, nil
}

func (s *coordination) RetireRestoredHolds(_ context.Context, ids []value.ID) error {
	if !slices.Equal(ids, []value.ID{caseID}) {
		return failure
	}
	return nil
}

func (s *coordination) Incompatible(_ context.Context, _ value.ID, ids []value.ID) ([]GrantRef, error) {
	if !slices.Equal(ids, []value.ID{caseID}) {
		return nil, failure
	}
	s.locks = append(s.locks, "recheck")
	return []GrantRef{{CaseID: caseID, AssignmentID: grantID}}, nil
}

func TestAssignmentAndReplay(t *testing.T) {
	s := &coordination{current: Locked{Status: "open", Version: 2, Listed: true}}
	use := ChangeAssignment{Work: work[AssignmentStore](s), Digest: digest, ReportsEnabled: true}
	run := func(op string, version int64, want error) model.Detail {
		t.Helper()
		view, err := use.Execute(t.Context(), credentials, Expected{Version: version}, op, "key", AssignmentInput{CaseID: caseID})
		if err != want {
			t.Fatalf("got %v want %v", err, want)
		}
		return view
	}
	run(ClaimOperation, 2, contract.ErrAssignmentDenied)
	s.locks = nil
	s.awards.candidate = actorID.Bytes
	if _, ok := run(ClaimOperation, 2, nil).(model.ParticipantCase); !ok || !slices.Equal(s.locks, []string{"profile", "pair", "case"}) {
		t.Fatal("missing current grant or wrong lock order", s.locks)
	}
	s.viewErr = contract.ErrNotFound
	if _, ok := run(ClaimOperation, 2, nil).(*model.PublicCase); !ok || len(s.awards.writes) != 1 {
		t.Fatal("replay restored revoked access")
	}
	run(ClaimOperation, 3, contract.ErrKeyReused)
	s.receipt = nil
	s.current.Status = "accepted"
	s.awards.active = &domain.Assignment{ID: grantID.Bytes, Responder: actorID.Bytes}
	run(ReleaseOperation, 1, contract.ErrVersionConflict)
	run(ReleaseOperation, 2, nil)
	run(ReleaseOperation, 2, nil)
	if len(s.awards.released) != 1 {
		t.Fatal("release repeated")
	}
}

func TestStaffPairLock(t *testing.T) {
	s := new(coordination)
	use := Staff{Store: s}
	if err := use.LockPair(t.Context(), caseID, actorID); err != nil || !slices.Equal(s.locks, []string{"pair"}) {
		t.Fatal("staff pair not locked", err)
	}
}

func TestStaffAppointmentAndRevocation(t *testing.T) {
	s := new(coordination)
	use := Staff{Store: s}
	in := contract.StaffAssignment{CaseID: caseID, ActorID: grantID, ResponderID: actorID, Status: "open", Version: 1, ExpectedVersion: 1}
	if err := use.Appoint(t.Context(), in); err != contract.ErrAssignmentDenied {
		t.Fatal("ineligible staff assignment", err)
	}
	s.awards.candidate = actorID.Bytes
	if err := use.Appoint(t.Context(), in); err != nil || len(s.awards.writes) != 1 {
		t.Fatal("eligible appointment", err)
	}
	if err := use.RevokeIncompatible(t.Context(), actorID, grantID); err != nil || !slices.Equal(s.locks, []string{"assigned", "recheck"}) {
		t.Fatal("eligibility recheck", err)
	}
	for _, reason := range []contract.Revocation{contract.ParticipantSuspended, contract.DeletionRequested, contract.VisibilityModerated} {
		if err := use.Revoke(t.Context(), caseID, grantID, actorID, reason, instant); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.released) != 4 || !s.released[0].Handoff || !s.released[1].Handoff || !s.released[2].Handoff || s.released[3].Handoff {
		t.Fatal("handoff ownership")
	}
	if err := use.Revoke(t.Context(), caseID, value.ID{}, actorID, contract.DeletionRequested, instant); err != contract.ErrAssignmentChanged {
		t.Fatal("missing grant", err)
	}
}
