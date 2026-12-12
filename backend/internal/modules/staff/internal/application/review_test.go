package application

import (
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/domain"
)

func TestReviewScopeAndStepUp(t *testing.T) {
	for _, tc := range []struct {
		protected, self, lock bool
		want                  string
	}{
		{false, false, false, ""}, {false, true, false, ""}, {true, true, false, "deny"}, {true, false, true, "step-up"},
	} {
		access := domain.ReviewAccess{Protected: tc.protected, Self: tc.self}
		var calls string
		record := func(action string) func() error { return func() error { calls += action; return nil } }
		if err := AuthorizeReview(access, record("deny"), record("step-up")); err != nil || calls != tc.want || access.LockApplicant() != tc.lock {
			t.Errorf("access %+v: calls %q, err %v", access, calls, err)
		}
	}
}
