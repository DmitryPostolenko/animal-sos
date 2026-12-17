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

type candidateDispatchStore struct {
	deadlineStore
	scheduled   contract.ResponseEvaluationSchedule
	scheduleErr error
}

func (s *candidateDispatchStore) ScheduleResponseEvaluation(_ context.Context, p contract.ResponseEvaluationSchedule) error {
	s.calls = append(s.calls, "schedule")
	s.scheduled = p
	return s.scheduleErr
}

func TestRecordCandidateDispatch(t *testing.T) {
	failed := errors.New("synthetic operation failure")
	base := time.Unix(100, 213)
	urgentWindow, standardWindow := 11*time.Minute+300*time.Millisecond, 31*time.Minute+450*time.Millisecond
	input := contract.CandidateDispatch{
		CaseID: value.ID{Valid: true, Bytes: [16]byte{1}}, EventID: value.ID{Valid: true, Bytes: [16]byte{2}},
		DispatchGeneration: 5, SourceAt: base, UrgentWindow: urgentWindow, StandardWindow: standardWindow,
	}
	for _, tc := range []struct {
		name, urgency           string
		observeErr, scheduleErr error
		wantWindow              time.Duration
		calls                   []string
	}{
		{"urgent", "urgent", nil, nil, urgentWindow, []string{"observe", "schedule"}},
		{"standard", "standard", nil, nil, standardWindow, []string{"observe", "schedule"}},
		{"nonurgent fallback", "other", nil, nil, standardWindow, []string{"observe", "schedule"}},
		{"failed observation does not schedule", "urgent", failed, nil, urgentWindow, []string{"observe"}},
		{"scheduled write error propagates", "standard", nil, failed, standardWindow, []string{"observe", "schedule"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := input
			p.Urgency = tc.urgency
			s := candidateDispatchStore{deadlineStore: deadlineStore{observeErr: tc.observeErr}, scheduleErr: tc.scheduleErr}
			wantErr := tc.observeErr
			if wantErr == nil {
				wantErr = tc.scheduleErr
			}
			if err := RecordCandidateDispatch(t.Context(), &s, p); !errors.Is(err, wantErr) || !slices.Equal(s.calls, tc.calls) {
				t.Fatalf("result=%v, calls=%v", err, s.calls)
			}
			due := base.Add(tc.wantWindow)
			if got := s.observation; got.CaseID != p.CaseID || got.DispatchGeneration != p.DispatchGeneration ||
				got.DueAt == nil || !got.DueAt.Equal(due) || got.State != "waiting_for_acceptance" {
				t.Fatalf("changed observation: %+v", got)
			}
			if slices.Contains(tc.calls, "schedule") && s.scheduled != (contract.ResponseEvaluationSchedule{
				EventID: p.EventID, DispatchGeneration: p.DispatchGeneration, DueAt: due,
			}) {
				t.Fatalf("changed scheduled deadline: %+v", s.scheduled)
			}
		})
	}
}
