package domain

import (
	"testing"
)

func TestEnrollmentProtectsExistingAreaAndSuspension(t *testing.T) {
	availability := "available"
	e := Enrollment{Intent: "both", Availability: &availability}
	if e.Decide(false, "") != AreaRequired || e.Decide(true, "suspended") != Keep || e.Decide(true, "approved") != Update {
		t.Error("incorrect profile decision")
	}
	e.HasArea = true
	if e.Decide(false, "") != Enroll || e.Decide(true, "approved") != AreaConflict {
		t.Error("area replacement allowed")
	}
	e.Intent = "request_help"
	if e.Decide(true, "approved") != Pause {
		t.Error("expected availability pause")
	}
}
