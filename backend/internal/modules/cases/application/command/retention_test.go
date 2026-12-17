package command

import (
	"context"
	"errors"
	"testing"
)

type expiredRequests struct {
	order   string
	failure error
}

func (r *expiredRequests) PruneCaseRequestKeys(context.Context) error {
	r.order += "cases "
	return r.failure
}
func (r *expiredRequests) PruneCaseLifecycleRequests(context.Context) error {
	r.order += "events "
	return nil
}
func (r *expiredRequests) PruneBlockRequests(context.Context) error { r.order += "blocks"; return nil }

func TestCaseRetention(t *testing.T) {
	r := &expiredRequests{failure: errors.New("first failed")}
	if err := Prune(t.Context(), r); !errors.Is(err, r.failure) || r.order != "cases events blocks" {
		t.Fatal("a receipt set or failure was skipped", err, r.order)
	}
}
