package command

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type visibilityFixture struct {
	t             *testing.T
	current       VisibilitySnapshot
	change        contract.StaffVisibilityChange
	active, event value.ID
	at            time.Time
	coarse        geo.Point
	update        VisibilityUpdate
	point         *geo.Point
	calls, failAt string
	fail          error
}

func (f *visibilityFixture) call(step string, argsOK bool) error {
	f.t.Helper()
	if !argsOK {
		f.t.Fatalf("wrong arguments for %s", step)
	}
	f.calls += step + " "
	if f.failAt == step {
		return f.fail
	}
	return nil
}

func (f *visibilityFixture) ReadCaseModeration(_ context.Context, id value.ID) (VisibilitySnapshot, error) {
	return f.current, f.call("read", id == f.change.Case.ID)
}

func (f *visibilityFixture) Assignment(_ context.Context, id value.ID) (value.ID, error) {
	err := f.call("assignment", id == f.change.Case.ID)
	if err == nil && !f.active.Valid {
		err = value.ErrMissing
	}
	return f.active, err
}

func (f *visibilityFixture) Clock(context.Context) (time.Time, error) {
	return f.at, f.call("clock", true)
}

func (f *visibilityFixture) ModerateCase(_ context.Context, p VisibilityUpdate) error {
	f.update = p
	return f.call("update", p.ID == f.change.Case.ID && p.At == f.at)
}

func (f *visibilityFixture) ChangeVisibility(_ context.Context, id value.ID, point *geo.Point) error {
	f.point = point
	return f.call("point", id == f.change.Case.ID)
}

func (f *visibilityFixture) RecordModeration(_ context.Context, id, actor value.ID, at time.Time) (value.ID, error) {
	return f.event, f.call("event", id == f.change.Case.ID && actor == f.change.Actor && at == f.at)
}

func (f *visibilityFixture) Handoff(_ context.Context, id value.ID) error {
	return f.call("handoff", id == f.change.Case.ID)
}

func (f *visibilityFixture) Dispatch(_ context.Context, event value.ID, at time.Time) error {
	return f.call("dispatch", event == f.event && at == f.at)
}

func (f *visibilityFixture) Revoke(_ context.Context, id, assignment, actor value.ID, cause contract.Revocation, at time.Time) error {
	return f.call("release", id == f.change.Case.ID && assignment == f.active && actor == f.change.Actor &&
		cause == contract.VisibilityModerated && at == f.at)
}

func (f *visibilityFixture) publicPoint(_ context.Context, region value.ID, exact geo.Point) (*geo.Point, error) {
	return &f.coarse, f.call("project", region == f.change.Case.RegionID && exact == f.current.Exact)
}

func newVisibilityFixture(t *testing.T, status, current, animal, action string, version int64, assigned bool) *visibilityFixture {
	id := func(n byte) value.ID { return value.ID{Bytes: [16]byte{n}, Valid: true} }
	f := &visibilityFixture{
		t:       t,
		current: VisibilitySnapshot{Visibility: current, State: current, Animal: animal, Situation: "injured", Exact: geo.Point{Lat: 2, Lon: 3}},
		change: contract.StaffVisibilityChange{
			Case:  contract.StaffLockedCase{ID: id(1), RegionID: id(2), Status: status, Version: version},
			Actor: id(3), Action: action,
		},
		event: id(4), at: time.Unix(1700000000, 0).UTC(), coarse: geo.Point{Lat: 2.1, Lon: 3.1},
	}
	if assigned {
		f.active = id(5)
	}
	return f
}

func (f *visibilityFixture) run(next, state string, allowed bool) error {
	s := Visibility{
		Store: f, PublicPoint: f.publicPoint, Revoker: f,
		Policy: func(current, situation, action string) (string, string, bool) {
			_ = f.call("policy", current == f.current.State && situation == f.current.Situation && action == f.change.Action)
			return next, state, allowed
		},
	}
	return s.Apply(f.t.Context(), f.change)
}

func TestVisibility(t *testing.T) {
	for _, tc := range []struct {
		name, status, current, action, next, state, animal, calls string
		version                                                   int64
		assigned, allowed, relisted, point                        bool
		want                                                      error
	}{
		{"active hide", "accepted", "restricted", "hide", "hidden", "hidden", "dog", "read policy assignment clock release update point event handoff ", 3, true, true, false, false, nil},
		{"open hide", "open", "listed", "hide", "hidden", "hidden", "dog", "read policy assignment clock update point event handoff ", 2, false, true, false, false, nil},
		{"terminal hide", "completed", "listed", "hide", "hidden", "hidden", "dog", "read policy assignment clock update point event ", 2, false, true, false, false, nil},
		{"restrict holds assignment", "accepted", "listed", "restrict", "restricted", "restricted", "dog", "read policy assignment clock update point event ", 2, true, true, false, false, nil},
		{"open restore", "open", "hidden", "restore", "listed", "normal", "dog", "read policy assignment project clock update point event dispatch ", 5, false, true, true, true, nil},
		{"assigned restore", "accepted", "restricted", "restore", "listed", "normal", "dog", "read policy assignment project clock update point event ", 3, true, true, false, true, nil},
		{"sensitive animal restore", "open", "hidden", "restore", "listed", "normal", "bird", "read policy assignment clock update point event dispatch ", 5, false, true, true, false, nil},
		{"sensitive visibility restore", "open", "hidden", "restore", "restricted", "normal", "dog", "read policy assignment clock update point event ", 5, false, true, false, false, nil},
		{"no-op at max", "open", "hidden", "hide", "hidden", "hidden", "dog", "read policy ", contract.MaxVersion, false, true, false, false, nil},
		{"policy denial before writes", "open", "listed", "restore", "", "", "dog", "read policy ", 2, false, false, false, false, contract.ErrVisibilityNotAllowed},
		{"max denies a change", "open", "listed", "hide", "hidden", "hidden", "dog", "read policy assignment ", contract.MaxVersion, false, true, false, false, contract.ErrVisibilityNotAllowed},
		{"release needs two versions", "accepted", "restricted", "hide", "hidden", "hidden", "dog", "read policy assignment ", contract.MaxVersion - 1, true, true, false, false, contract.ErrVisibilityNotAllowed},
		{"single increment at penultimate", "open", "listed", "hide", "hidden", "hidden", "dog", "read policy assignment clock update point event handoff ", contract.MaxVersion - 1, false, true, false, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newVisibilityFixture(t, tc.status, tc.current, tc.animal, tc.action, tc.version, tc.assigned)
			if err := f.run(tc.next, tc.state, tc.allowed); err != tc.want || f.calls != tc.calls {
				t.Fatalf("visibility returned %v and called %q, want %v and %q", err, f.calls, tc.want, tc.calls)
			}
			if f.update.ID.Valid && (f.update.Visibility != tc.next || f.update.State != tc.state || f.update.Relisted != tc.relisted) {
				t.Fatalf("unexpected persisted transition: %+v", f.update)
			}
			if (f.point != nil) != tc.point || (f.point != nil && *f.point != f.coarse) {
				t.Fatal("the stored public point did not match the permitted Geo projection")
			}
		})
	}
}

func TestVisibilityStorageFailure(t *testing.T) {
	for _, tc := range []struct {
		step, calls string
		cause       error
	}{
		{"release", "read policy assignment clock release ", contract.ErrTransition},
		{"update", "read policy assignment clock release update ", errors.New("case write failed")},
		{"point", "read policy assignment clock release update point ", errors.New("point write failed")},
		{"event", "read policy assignment clock release update point event ", errors.New("event write failed")},
		{"handoff", "read policy assignment clock release update point event handoff ", errors.New("handoff failed")},
	} {
		t.Run(tc.step, func(t *testing.T) {
			f := newVisibilityFixture(t, "accepted", "restricted", "dog", "hide", 3, true)
			f.failAt, f.fail = tc.step, tc.cause
			if err := f.run("hidden", "hidden", true); err != tc.cause || f.calls != tc.calls {
				t.Fatalf("failed write returned %v and called %q, want %v and %q", err, f.calls, tc.cause, tc.calls)
			}
		})
	}
}
