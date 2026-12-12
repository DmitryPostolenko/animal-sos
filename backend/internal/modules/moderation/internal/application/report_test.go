package application

import (
	"context"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/domain"
)

type reportStore struct {
	deny  error
	found bool
	calls string
}

func (s *reportStore) Authorize(context.Context) error { s.calls += "authorize"; return s.deny }
func (s *reportStore) Previous(context.Context) ([]byte, bool, error) {
	s.calls += " previous"
	return []byte("prior"), s.found, nil
}

func (s *reportStore) Replay(context.Context) error { s.calls += " replay"; return nil }
func (s *reportStore) Submit(context.Context) error { s.calls += " submit"; return nil }
func (s *reportStore) Appeal(context.Context) error { s.calls += " appeal"; return nil }
func (s *reportStore) Record(context.Context) error { s.calls += " record"; return nil }
func TestReportAuthorizationPrecedesReceipts(t *testing.T) {
	for _, tc := range []struct {
		op, digest string
		found      bool
		deny, err  error
		want       string
	}{
		{"submit", "prior", true, context.Canceled, context.Canceled, "authorize"},
		{"submit", "prior", true, nil, nil, "authorize previous replay"},
		{"submit", "changed", true, nil, domain.ErrReused, "authorize previous"},
		{"submit", "new", false, nil, nil, "authorize previous submit record"},
		{"appeal", "new", false, nil, nil, "authorize previous appeal record"},
	} {
		s := &reportStore{deny: tc.deny, found: tc.found}
		if err := Apply(t.Context(), s, tc.op, []byte(tc.digest)); err != tc.err || s.calls != tc.want {
			t.Errorf("got %q, want %q", s.calls, tc.want)
		}
	}
}
