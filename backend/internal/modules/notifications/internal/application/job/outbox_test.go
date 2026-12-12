package job

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type sink struct {
	leases                []Lease
	current               Event
	failures              map[value.ID]error
	candidates, lost      bool
	observations, retried int
	status, kind, signal  string
	due                   time.Time
	pending               []StalledCase
}

func (s *sink) Claim(_ context.Context, kinds []string, limit, attempts, seconds int32) ([]Lease, error) {
	if limit > 16 || attempts != 5 || seconds != 30 || !slices.Contains(kinds, "case_message") || slices.Contains(kinds, "assignment_handoff") {
		return nil, errors.New("invalid claim")
	}
	return s.leases, nil
}
func (s *sink) Retry(_ context.Context, _ Lease, attempts, delay int32) error {
	if attempts != 5 || delay < 500 {
		return errors.New("retry outside window")
	}
	s.retried++
	return nil
}
func (s *sink) Moderation(_ context.Context, limit int) (int, error) { return limit, nil }
func (s *sink) Event(_ context.Context, l Lease) (Event, error)      { return s.current, s.failures[l.ID] }
func (s *sink) Notify(_ context.Context, _ value.ID, kind string) (bool, error) {
	s.kind = kind
	return true, nil
}
func (s *sink) Finish(_ context.Context, _ Lease, status string) (bool, error) {
	s.status = status
	return !s.lost, nil
}
func (s *sink) Dispatch(_ context.Context, _, _ value.ID, kind string) (bool, error) {
	s.kind = kind
	return s.candidates, nil
}
func (s *sink) Observe(_ context.Context, _ value.ID, _ int32, state string, _ *time.Time) error {
	s.observations++
	s.kind = state
	return nil
}
func (s *sink) Signal(_ context.Context, _ value.ID, kind string, due time.Time) error {
	s.signal = kind
	s.due = due
	return nil
}
func (s *sink) Schedule(_ context.Context, _ value.ID, _ int32, due time.Time) error {
	s.due = due
	return nil
}
func (s *sink) Candidates(context.Context, value.ID) (bool, error) { return s.candidates, nil }
func (s *sink) Stalled(context.Context, ResponseThresholds, int32) ([]StalledCase, error) {
	return s.pending, nil
}
func (s *sink) outbox() Outbox {
	return Outbox{Queue: s, Thresholds: ResponseThresholds{Urgent: time.Minute, Standard: time.Hour},
		Work: func(ctx context.Context, fn func(context.Context, Delivery) error) error {
			before := *s
			if err := fn(ctx, s); err != nil {
				*s = before
				return err
			}
			return nil
		}}
}

func TestOutbox(t *testing.T) {
	bad := value.ID{Valid: true}
	failure := errors.New("synthetic failure")
	s := &sink{current: Event{Kind: "case_message"}, leases: []Lease{{ID: bad}, {ID: value.ID{Valid: true, Bytes: [16]byte{1}}}}, failures: map[value.ID]error{bad: failure}}
	queue := s.outbox()
	if n, err := queue.Process(t.Context()); n != 2 || !errors.Is(err, failure) || s.retried != 1 || s.status != "done" || s.kind != "case_message_received" {
		t.Fatal("failed item changed adjacent work")
	}
	if count, err := queue.Moderation(t.Context()); err != nil || count != 16 {
		t.Fatal("unexpected moderation batch")
	}
	s.kind = ""
	s.status = ""
	s.lost = true
	if err := queue.Deliver(t.Context(), s.leases[1]); err != nil || s.kind != "" || s.status != "" {
		t.Fatal("lease loss did not roll back participant notice")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := queue.Process(ctx); !errors.Is(err, context.Canceled) || s.retried != 1 {
		t.Fatal("processed after cancellation")
	}
}

func TestResponseSignals(t *testing.T) {
	now := time.Unix(100, 0)
	s := &sink{current: Event{Kind: "evaluate_case_dispatch", SourceAt: now, Urgency: "urgent"}}
	queue := s.outbox()
	run := func() {
		t.Helper()
		s.signal = ""
		s.status = ""
		if err := queue.Deliver(t.Context(), Lease{}); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if s.status != "superseded" || s.observations != 0 {
		t.Fatal("evaluated a stale dispatch")
	}
	s.current.CurrentDispatch = true
	run()
	if s.signal != "no_candidates" || !s.due.Equal(now) {
		t.Fatal("no-candidate escalation delayed")
	}
	s.candidates = true
	run()
	if s.kind != "waiting_for_acceptance" || !s.due.Equal(now.Add(time.Minute)) || s.signal != "" {
		t.Fatal("urgent deadline changed")
	}
	s.current.Evaluated = true
	run()
	if s.observations != 2 {
		t.Fatal("re-evaluated a restored dispatch")
	}
	s.current.Kind = "evaluate_case_response"
	s.current.DueAt = new(s.due)
	run()
	if s.signal != "no_response" {
		t.Fatal("missed overdue response")
	}
	s.candidates = false
	s.current.ResponseSignaled = true
	run()
	if s.signal != "" {
		t.Fatal("replayed a different signal")
	}
	s.current.ResponseSignaled = false
	run()
	if s.signal != "no_candidates" || s.observations != 3 {
		t.Fatal("missed loss of eligibility")
	}
	s.pending = []StalledCase{{UpdatedAt: now}}
	if err := queue.Stalled(t.Context()); err != nil || s.signal != "stalled" || !s.due.Equal(now.Add(time.Hour)) {
		t.Fatal("stalled case deadline changed")
	}
}
