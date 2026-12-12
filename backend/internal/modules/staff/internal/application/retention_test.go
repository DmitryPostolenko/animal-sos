package application

import (
	"context"
	"errors"
	"testing"
)

type staffExpiry struct {
	order   string
	failure error
}

func (r *staffExpiry) PrunePending(context.Context) error      { r.order += "pending "; return nil }
func (r *staffExpiry) PruneSessions(context.Context) error     { r.order += "sessions "; return r.failure }
func (r *staffExpiry) PruneRoleRequests(context.Context) error { r.order += "roles "; return nil }
func (r *staffExpiry) PruneDirectoryRequests(context.Context) error {
	r.order += "directory "
	return nil
}
func (r *staffExpiry) PruneMediaGrants(context.Context) error { r.order += "grants"; return nil }

func TestStaffRetention(t *testing.T) {
	r := &staffExpiry{failure: errors.New("session sweep failed")}
	if err := Prune(t.Context(), r); err != r.failure || r.order != "pending sessions " {
		t.Fatal("sweep continued after failure", err, r.order)
	}
	*r = staffExpiry{}
	if err := Prune(t.Context(), r); err != nil || r.order != "pending sessions roles directory grants" {
		t.Fatal(err, r.order)
	}
}
