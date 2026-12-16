package command

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func TestRecordEmptyDispatch(t *testing.T) {
	failed := errors.New("synthetic failure")
	input := contract.EmptyDispatch{
		CaseID: value.ID{Valid: true, Bytes: [16]byte{1}}, DispatchGeneration: 5, SourceAt: time.Unix(100, 0),
	}
	for _, tc := range []struct {
		name                  string
		observeErr, signalErr error
		calls                 []string
	}{
		{"observation then signal", nil, nil, []string{"observe", "signal"}},
		{"observation failure stops signal", failed, nil, []string{"observe"}},
		{"signal failure propagates", nil, failed, []string{"observe", "signal"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := deadlineStore{observeErr: tc.observeErr, signalErr: tc.signalErr}
			wantErr := tc.observeErr
			if wantErr == nil {
				wantErr = tc.signalErr
			}
			if err := RecordEmptyDispatch(t.Context(), &s, input); !errors.Is(err, wantErr) || !slices.Equal(s.calls, tc.calls) {
				t.Fatalf("result=%v, calls=%v", err, s.calls)
			}
			if p := s.observation; p.CaseID != input.CaseID || p.DispatchGeneration != input.DispatchGeneration ||
				p.DueAt != nil || p.State != "no_candidates" {
				t.Fatalf("changed immediate observation: %+v", p)
			}
			if slices.Contains(tc.calls, "signal") && (s.signalID != input.CaseID || s.signal != "no_candidates" || !s.due.Equal(input.SourceAt)) {
				t.Fatalf("changed immediate signal: %s at %v", s.signal, s.due)
			}
		})
	}
}
