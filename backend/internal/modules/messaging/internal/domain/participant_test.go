package domain

import (
	"testing"
)

func TestCursorBindingChangesWithVisibility(t *testing.T) {
	p := Participant{CaseID: "case", ActorID: "actor", AssignmentID: "assignment"}
	initial := p.Binding()
	p.Revision++
	if p.Binding() == initial {
		t.Error("stale moderation cursor")
	}
	p.Revision = 0
	p.AssignmentID = "replacement"
	if p.Binding() == initial {
		t.Error("stale assignment cursor")
	}
}
