package domain

import "testing"

func TestStaffLifecycle(t *testing.T) {
	open := Case{"open", 3}
	active := Case{"accepted", 4}
	closed := Case{"completed", 5}
	for _, tc := range []struct {
		action  string
		source  Case
		grant   bool
		target  Case
		version int64
		want    error
	}{
		{"release", open, false, Case{}, 0, ErrTransition},
		{"complete", open, false, Case{}, 0, nil},
		{"progress", active, false, Case{}, 0, ErrTransition},
		{"reopen", active, true, Case{}, 0, ErrTransition},
		{"reopen", closed, false, Case{}, 0, nil},
		{"merge", active, true, closed, 4, ErrVersion},
		{"merge", active, true, closed, 5, ErrTransition},
		{"merge", active, true, open, 3, nil},
		{"merge", open, false, Case{"open", MaxVersion}, MaxVersion, ErrTransition},
		{"cancel", closed, false, Case{}, 0, ErrTransition},
		{"unknown", open, false, Case{}, 0, ErrTransition},
	} {
		if err := tc.source.CheckStaffAction(tc.action, tc.grant, tc.source.Version, tc.target, tc.version); err != tc.want {
			t.Errorf("%s from %s: %v, want %v", tc.action, tc.source.Status, err, tc.want)
		}
	}
}

func TestClosureInput(t *testing.T) {
	if _, err := Cancel("policy_violation", "", false); err != ErrInvalid {
		t.Fatal("reporter could cancel for policy")
	}
	if _, err := Cancel("policy_violation", "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := Complete("handed_over", ""); err != ErrInvalid {
		t.Fatal("missing outcome note")
	}
	if _, err := Complete("rescued", "example"); err != ErrInvalid {
		t.Fatal("unknown outcome")
	}
	if change, err := Complete("handed_over", "example"); err != nil || change.Status != "completed" || change.Note != "example" {
		t.Fatal("lost concrete outcome")
	}
}
