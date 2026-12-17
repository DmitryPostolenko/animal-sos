package domain

import "testing"

func TestAppointment(t *testing.T) {
	previous := &Assignment{ID: ID{1}, Responder: ID{2}}
	candidate := ID{3}
	for _, test := range []struct {
		name      string
		state     Case
		version   int64
		active    *Assignment
		candidate ID
		replace   bool
		want      error
	}{
		{"new", Case{"open", 1}, 1, nil, candidate, false, nil},
		{"replacement", Case{"in_progress", 4}, 4, previous, candidate, true, nil},
		{"explicit consent before version", Case{"accepted", 4}, 3, previous, candidate, false, ErrAssigned},
		{"version before same responder", Case{"accepted", 4}, 3, previous, previous.Responder, true, ErrVersion},
		{"same responder", Case{"accepted", 4}, 4, previous, previous.Responder, true, ErrAssigned},
		{"missing active grant", Case{"accepted", 4}, 4, nil, candidate, true, ErrTransition},
		{"unexpected active grant", Case{"open", 4}, 4, previous, candidate, true, ErrTransition},
		{"terminal", Case{"completed", 4}, 4, nil, candidate, false, ErrTransition},
		{"overflow", Case{"open", MaxVersion}, MaxVersion, nil, candidate, false, ErrTransition},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.state.CheckAppointment(test.version, test.candidate, test.replace, test.active); got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}
