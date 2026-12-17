package domain

import (
	"testing"
)

func TestCompletionChecksCurrentAccessBeforeSuccess(t *testing.T) {
	ready := Completion{OwnerActive: true, CaseActive: true, Allowed: true, Success: true}
	if ready.State() != "ready" {
		t.Fatal("valid completion rejected")
	}
	for i := range 3 {
		c := ready
		switch i {
		case 0:
			c.OwnerActive = false
		case 1:
			c.CaseActive = false
		case 2:
			c.Allowed = false
		}
		if c.State() != "failed" {
			t.Error("rendered images exposed after revocation")
		}
	}
	ready.Success = false
	if ready.State() != "queued" {
		t.Error("expected retry")
	}
	ready.Attempts = MaxAttempts
	if ready.State() != "failed" {
		t.Error("retry budget exceeded")
	}
}
