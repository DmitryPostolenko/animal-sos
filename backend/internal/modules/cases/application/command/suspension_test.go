package command

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type suspensionProbe struct {
	trace     []string
	target    value.ID
	actor     value.ID
	ids       [2]value.ID
	grant     value.ID
	now       time.Time
	failAt    string
	err       error
	released  GrantRef
	handedOff value.ID
}

func (p *suspensionProbe) step(call string) error {
	p.trace = append(p.trace, call)
	if p.failAt == call {
		return p.err
	}
	return nil
}

func (p *suspensionProbe) LockSuspensionCases(_ context.Context, target value.ID) ([]contract.SuspensionCase, error) {
	p.target = target
	return []contract.SuspensionCase{{ID: p.ids[0]}, {ID: p.ids[1]}}, p.step("locks")
}
func (p *suspensionProbe) Clock(context.Context) (time.Time, error) {
	return p.now, p.step("clock")
}
func (p *suspensionProbe) Assignment(_ context.Context, id value.ID) (value.ID, error) {
	if id == p.ids[0] {
		if err := p.step("missing assignment"); err != nil {
			return value.ID{}, err
		}
		return value.ID{}, value.ErrMissing
	}
	return p.grant, p.step("active assignment")
}
func (p *suspensionProbe) Handoff(_ context.Context, id value.ID) error {
	p.handedOff = id
	return p.step("handoff")
}
func (p *suspensionProbe) Revoke(_ context.Context, id, assignment, actor value.ID, cause contract.Revocation, at time.Time) error {
	if actor != p.actor || cause != contract.ParticipantSuspended || at != p.now {
		return errors.New("suspension revocation lost actor, reason or original clock")
	}
	p.released = GrantRef{CaseID: id, AssignmentID: assignment}
	return p.step("revoke")
}

func suspensionFixtureID(n byte) value.ID { return value.ID{Valid: true, Bytes: [16]byte{n}} }

func TestRescueCoordinatesLockedCasesInCallerOrder(t *testing.T) {
	actor, target := suspensionFixtureID(1), suspensionFixtureID(2)
	// Deliberately nonascending: do not reorder the caller's checked list.
	ids := [2]value.ID{suspensionFixtureID(7), suspensionFixtureID(3)}
	grant := suspensionFixtureID(8)
	p := &suspensionProbe{actor: actor, ids: ids, grant: grant, now: time.Unix(10, 0)}
	use := Suspension{Store: p, Revoker: p}
	locked, err := use.LockCases(t.Context(), target)
	if err != nil || p.target != target || !slices.Equal(locked, []contract.SuspensionCase{{ID: ids[0]}, {ID: ids[1]}}) {
		t.Fatalf("wrong locked cases or target: %v, %v", locked, err)
	}
	err = use.Coordinate(t.Context(), actor, ids[:])
	want := []string{"locks", "clock", "missing assignment", "handoff", "active assignment", "revoke"}
	if err != nil || !slices.Equal(p.trace, want) || p.released != (GrantRef{CaseID: ids[1], AssignmentID: grant}) || p.handedOff != ids[0] {
		t.Fatalf("wrong coordination: %v, %v, %+v, %v", err, p.trace, p.released, p.handedOff)
	}
}

func TestRescueSuspensionKeepsEmptyClockReadAndStopsOnFailure(t *testing.T) {
	ids := [2]value.ID{suspensionFixtureID(7), suspensionFixtureID(3)}
	errFixture := errors.New("synthetic transaction failure")
	for _, tc := range []struct {
		name, fail string
		ids        []value.ID
		want       []string
	}{
		{"empty", "", nil, []string{"clock"}},
		{"clock fails", "clock", ids[:], []string{"clock"}},
		{"assignment fails", "missing assignment", ids[:], []string{"clock", "missing assignment"}},
		{"handoff fails", "handoff", ids[:], []string{"clock", "missing assignment", "handoff"}},
		{"release fails", "revoke", []value.ID{ids[1], ids[0]}, []string{"clock", "active assignment", "revoke"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &suspensionProbe{ids: ids, grant: suspensionFixtureID(8), now: time.Unix(10, 0), failAt: tc.fail, err: errFixture}
			got := (Suspension{Store: p, Revoker: p}).Coordinate(t.Context(), p.actor, tc.ids)
			if !slices.Equal(p.trace, tc.want) || tc.fail != "" && got != errFixture || tc.fail == "" && got != nil {
				t.Fatalf("wrong failure handling: got %v, trace %v", got, p.trace)
			}
		})
	}
}
