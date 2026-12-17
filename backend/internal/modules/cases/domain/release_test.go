package domain

import (
	"slices"
	"testing"
)

func TestReleaseEffects(t *testing.T) {
	for _, test := range []struct {
		cause   Revocation
		reason  string
		notices []string
		handoff bool
	}{
		{Blocked, "participant_block", []string{"operator_case_blocked"}, true},
		{EligibilityLost, "eligibility_changed", []string{"case_assignment_released", "operator_eligibility_changed"}, true},
		{Suspended, "participant_suspended", []string{"case_assignment_released"}, true},
		{Deletion, "deletion_requested", []string{"case_assignment_released"}, true},
		{Hidden, "case_visibility_moderated", []string{"case_assignment_released"}, false},
	} {
		got, err := test.cause.Release()
		if err != nil || got.Reason != test.reason || got.Handoff != test.handoff || !slices.Equal(got.Notices, test.notices) {
			t.Errorf("revocation %d: %+v, %v", test.cause, got, err)
		}
		manual := RequestedRelease(test.reason)
		if manual.Handoff || !slices.Equal(manual.Notices, []string{"case_assignment_released"}) {
			t.Fatal("a user-provided reason selected operational effects")
		}
	}
	if _, err := Revocation(0).Release(); err != ErrTransition {
		t.Fatal("unknown revocation succeeded")
	}
}

func TestAssigneeRelease(t *testing.T) {
	active := &Assignment{Responder: ID{1}}
	current := Case{Status: "in_progress", Version: 3}
	for _, test := range []struct {
		actor   ID
		listed  bool
		version int64
		want    error
	}{
		{ID{2}, false, 1, ErrHidden},
		{ID{2}, true, 1, ErrIneligible},
		{ID{1}, false, 2, ErrVersion},
		{ID{1}, false, 3, nil},
	} {
		if err := current.CheckRelease(active, test.actor, test.listed, test.version); err != test.want {
			t.Errorf("got %v, want %v", err, test.want)
		}
	}
	if err := current.CheckRelease(nil, ID{1}, true, 3); err != ErrIneligible {
		t.Fatal("release without a current grant succeeded")
	}
}
