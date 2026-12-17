package command

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type deadlineStore struct {
	calls                          []string
	readID, signalID               value.ID
	observation                    contract.ResponseObservation
	signal                         string
	due                            time.Time
	available, found               bool
	readErr, observeErr, signalErr error
}

func (s *deadlineStore) ReadResponseCandidates(_ context.Context, id value.ID) (bool, bool, error) {
	s.calls = append(s.calls, "read")
	s.readID = id
	return s.available, s.found, s.readErr
}

func (s *deadlineStore) ObserveCaseResponse(_ context.Context, p contract.ResponseObservation) error {
	s.calls = append(s.calls, "observe")
	s.observation = p
	return s.observeErr
}

func (s *deadlineStore) Signal(_ context.Context, id value.ID, kind string, due time.Time) error {
	s.calls = append(s.calls, "signal")
	s.signalID, s.signal, s.due = id, kind, due
	return s.signalErr
}

func TestEvaluateResponseDeadline(t *testing.T) {
	failed := errors.New("failed step")
	input := contract.ResponseDeadline{
		CaseID: value.ID{Valid: true, Bytes: [16]byte{1}}, DispatchGeneration: 5, DueAt: time.Unix(100, 0),
	}
	for _, tc := range []struct {
		name    string
		store   deadlineStore
		calls   []string
		signal  string
		applied bool
		err     error
	}{
		{"candidates retained", deadlineStore{found: true, available: true}, []string{"read", "signal"}, "no_response", true, nil},
		{"all candidates lost", deadlineStore{found: true}, []string{"read", "observe", "signal"}, "no_candidates", true, nil},
		{"missing read", deadlineStore{}, []string{"read"}, "", false, nil},
		{"failed read", deadlineStore{readErr: failed}, []string{"read"}, "", false, failed},
		{"failed observation", deadlineStore{found: true, observeErr: failed}, []string{"read", "observe"}, "", false, failed},
		{"failed signal", deadlineStore{found: true, signalErr: failed}, []string{"read", "observe", "signal"}, "no_candidates", false, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.store
			ok, err := EvaluateResponseDeadline(t.Context(), &s, input)
			if ok != tc.applied || !errors.Is(err, tc.err) || !slices.Equal(s.calls, tc.calls) || s.readID != input.CaseID {
				t.Fatalf("operation = %t, %v via %v", ok, err, s.calls)
			}
			if slices.Contains(tc.calls, "observe") {
				p := s.observation
				if p.CaseID != input.CaseID || p.DispatchGeneration != input.DispatchGeneration || p.State != "no_candidates" ||
					p.DueAt == nil || !p.DueAt.Equal(input.DueAt) {
					t.Fatalf("changed observation: %+v", p)
				}
			}
			if s.signal != tc.signal || (tc.signal != "" && (s.signalID != input.CaseID || !s.due.Equal(input.DueAt))) {
				t.Fatalf("signal = %s at %s for %v", s.signal, s.due, s.signalID)
			}
		})
	}
}
