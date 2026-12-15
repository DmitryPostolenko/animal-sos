package job

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/domain"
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

func (s *sink) ClaimCaseJobs(_ context.Context, p casecontract.OutboxClaim) ([]Lease, error) {
	if p.BatchSize != 1 || p.MaxAttempts != 5 || p.LeaseSeconds != 30 ||
		!slices.Contains(p.Kinds, "case_message") || slices.Contains(p.Kinds, "assignment_handoff") {
		return nil, errors.New("invalid claim")
	}
	if len(s.leases) == 0 {
		return nil, nil
	}
	next := s.leases[:1]
	s.leases = s.leases[1:]
	return next, nil
}
func (s *sink) RetryCaseJob(_ context.Context, p casecontract.OutboxRetry) error {
	if p.MaxAttempts != 5 || p.DelayMillis < 500 {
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
func (s *sink) AcknowledgeCaseJob(_ context.Context, p casecontract.OutboxAcknowledgement) (bool, error) {
	s.status = string(p.Outcome)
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
func (s *sink) ScheduleResponseEvaluation(_ context.Context, p casecontract.ResponseEvaluationSchedule) error {
	s.due = p.DueAt
	return nil
}
func (s *sink) Candidates(context.Context, value.ID) (bool, error) { return s.candidates, nil }
func (s *sink) Stalled(context.Context, ResponseThresholds, int32) ([]StalledCase, error) {
	return s.pending, nil
}
func (s *sink) outbox() Outbox {
	return Outbox{Claimer: s, Retrier: s, Queue: s, Thresholds: ResponseThresholds{Urgent: time.Minute, Standard: time.Hour},
		Work: func(ctx context.Context, fn func(context.Context, Delivery) error) error {
			before := *s
			if err := fn(ctx, s); err != nil {
				*s = before
				return err
			}
			return nil
		}}
}

type caseClaimSink struct {
	request casecontract.OutboxClaim
	calls   int
	lease   casecontract.OutboxLease
	err     error
}

func (s *caseClaimSink) ClaimCaseJobs(_ context.Context, p casecontract.OutboxClaim) ([]casecontract.OutboxLease, error) {
	s.request = p
	s.calls++
	if p.BatchSize == 0 || s.err != nil {
		return nil, s.err
	}
	return []casecontract.OutboxLease{s.lease}, nil
}

func TestOutboxClaimsThroughCaseOwner(t *testing.T) {
	wantKinds := []string{
		"evaluate_case_dispatch", "evaluate_case_response", "case_assigned", "case_assignment_released", "case_message",
		"case_progress", "case_location_changed", "case_updated", "case_completed", "case_cancelled",
	}
	for _, tc := range []struct {
		name            string
		requested, want int32
	}{
		{"negative", -2, 0},
		{"zero", 0, 0},
		{"single", 1, 1},
		{"batch", 5, 5},
		{"clamped", 99, 16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lease := Lease{
				ID:         value.ID{Valid: true, Bytes: [16]byte{1}},
				EventID:    value.ID{Valid: true, Bytes: [16]byte{2}},
				LeaseToken: value.ID{Valid: true, Bytes: [16]byte{3}},
				Attempts:   2,
			}
			owner := &caseClaimSink{lease: lease}
			queue := (&sink{}).outbox()
			queue.Claimer = owner
			items, err := queue.Claim(t.Context(), tc.requested)
			if err != nil || owner.calls != 1 || !slices.Equal(owner.request.Kinds, wantKinds) ||
				owner.request.BatchSize != tc.want || owner.request.MaxAttempts != 5 || owner.request.LeaseSeconds != 30 {
				t.Fatalf("claim did not pass the unchanged inbox policy to the Cases owner: %v", err)
			}
			if (tc.want == 0 && len(items) != 0) || (tc.want != 0 && !slices.Equal(items, []Lease{lease})) {
				t.Fatal("claim changed the owner's returned leases")
			}
		})
	}
	owner := &caseClaimSink{err: errors.New("synthetic claim failure")}
	queue := (&sink{}).outbox()
	queue.Claimer = owner
	if _, err := queue.Claim(t.Context(), 1); !errors.Is(err, owner.err) {
		t.Fatal("claim hid a technical error")
	}
}

func TestOutbox(t *testing.T) {
	bad := value.ID{Valid: true}
	failure := errors.New("synthetic failure")
	s := &sink{current: Event{Kind: "case_message"}, leases: []Lease{{ID: bad}, {ID: value.ID{Valid: true, Bytes: [16]byte{1}}}}, failures: map[value.ID]error{bad: failure}}
	good := s.leases[1]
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
	if err := queue.Deliver(t.Context(), good); err != nil || s.kind != "" || s.status != "" {
		t.Fatal("lease loss did not roll back participant notice")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := queue.Process(ctx); !errors.Is(err, context.Canceled) || s.retried != 1 {
		t.Fatal("processed after cancellation")
	}
}

type caseRetrySink struct {
	ctx      context.Context
	requests []casecontract.OutboxRetry
	err      error
	after    func() bool
	outside  bool
}

func (s *caseRetrySink) RetryCaseJob(ctx context.Context, p casecontract.OutboxRetry) error {
	s.ctx = ctx
	s.requests = append(s.requests, p)
	s.outside = s.after()
	return s.err
}

func TestOutboxRetriesThroughCaseOwner(t *testing.T) {
	lease := Lease{
		ID:         value.ID{Valid: true, Bytes: [16]byte{1, 2, 3, 4}},
		LeaseToken: value.ID{Valid: true, Bytes: [16]byte{5}},
		Attempts:   3,
	}
	failedDelivery := errors.New("synthetic failed delivery")
	failedRetry := errors.New("synthetic failed retry")
	newWorker := func() Outbox {
		return (&sink{leases: []Lease{lease}, failures: map[value.ID]error{lease.ID: failedDelivery}}).outbox()
	}
	t.Run("original policy and both errors after rollback", func(t *testing.T) {
		queue := newWorker()
		work := queue.Work
		finished := false
		queue.Work = func(ctx context.Context, fn func(context.Context, Delivery) error) error {
			err := work(ctx, fn)
			finished = true
			return err
		}
		owner := &caseRetrySink{err: failedRetry, after: func() bool { return finished }}
		queue.Retrier = owner
		ctx := t.Context()
		n, err := queue.Process(ctx)
		want := casecontract.OutboxRetry{
			JobID: lease.ID, LeaseToken: lease.LeaseToken, MaxAttempts: 5, DelayMillis: domain.RetryDelayMillis(lease.ID.Bytes, lease.Attempts),
		}
		if n != 1 || !errors.Is(err, failedDelivery) || !errors.Is(err, failedRetry) ||
			!slices.Equal(owner.requests, []casecontract.OutboxRetry{want}) || !owner.outside || owner.ctx != ctx {
			t.Fatalf("failed delivery did not retry the exact lease through Cases after rollback: %v", err)
		}
	})
	t.Run("cancellation after delivery suppresses retry", func(t *testing.T) {
		queue := newWorker()
		work := queue.Work
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		queue.Work = func(ctx context.Context, fn func(context.Context, Delivery) error) error {
			err := work(ctx, fn)
			cancel()
			return err
		}
		owner := &caseRetrySink{after: func() bool { return true }}
		queue.Retrier = owner
		n, err := queue.Process(ctx)
		if n != 1 || !errors.Is(err, context.Canceled) || !errors.Is(err, failedDelivery) || len(owner.requests) != 0 {
			t.Fatalf("canceled delivery should preserve the failure without retry: %v", err)
		}
	})
}

type acknowledgementSink struct {
	*sink
	requests        []casecontract.OutboxAcknowledgement
	noticeBeforeAck []string
}

func (s *acknowledgementSink) AcknowledgeCaseJob(_ context.Context, p casecontract.OutboxAcknowledgement) (bool, error) {
	s.requests = append(s.requests, p)
	s.noticeBeforeAck = append(s.noticeBeforeAck, s.kind)
	return true, nil
}

func TestOutboxAcknowledgesCaseLease(t *testing.T) {
	for _, tc := range []struct {
		kind, notice string
		outcome      casecontract.OutboxOutcome
	}{
		{"case_message", "case_message_received", casecontract.OutboxDone},
		{"evaluate_case_dispatch", "", casecontract.OutboxSuperseded},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s := &acknowledgementSink{sink: &sink{current: Event{Kind: tc.kind}}}
			queue := s.outbox()
			queue.Work = func(ctx context.Context, fn func(context.Context, Delivery) error) error {
				return fn(ctx, s)
			}
			lease := Lease{
				ID:         value.ID{Valid: true, Bytes: [16]byte{1}},
				EventID:    value.ID{Valid: true, Bytes: [16]byte{2}},
				LeaseToken: value.ID{Valid: true, Bytes: [16]byte{3}},
			}
			err := queue.Deliver(t.Context(), lease)
			want := casecontract.OutboxAcknowledgement{JobID: lease.ID, LeaseToken: lease.LeaseToken, Outcome: tc.outcome}
			if err != nil || !slices.Equal(s.noticeBeforeAck, []string{tc.notice}) ||
				!slices.Equal(s.requests, []casecontract.OutboxAcknowledgement{want}) {
				t.Fatalf("delivery did not acknowledge the original lease once through its case owner: %v", err)
			}
		})
	}
}

type responseScheduleSink struct {
	*sink
	requests          []casecontract.ResponseEvaluationSchedule
	err               error
	afterObserve      bool
	beforeAcknowledge bool
	observedDue       time.Time
}

func (s *responseScheduleSink) Observe(ctx context.Context, id value.ID, generation int32, state string, due *time.Time) error {
	if due != nil {
		s.observedDue = *due
	}
	return s.sink.Observe(ctx, id, generation, state, due)
}

func (s *responseScheduleSink) ScheduleResponseEvaluation(_ context.Context, p casecontract.ResponseEvaluationSchedule) error {
	s.requests = append(s.requests, p)
	s.afterObserve = s.observations == 1 && s.kind == "waiting_for_acceptance" && s.observedDue.Equal(p.DueAt)
	s.beforeAcknowledge = s.status == ""
	return s.err
}

func TestOutboxSchedulesResponseThroughCases(t *testing.T) {
	now := time.Unix(100, 0)
	failed := errors.New("synthetic failed schedule")
	for _, tc := range []struct {
		name   string
		err    error
		status string
	}{
		{"verified waiting observation then schedule then acknowledge", nil, "done"},
		{"failed schedule does not acknowledge", failed, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eventID := value.ID{Valid: true, Bytes: [16]byte{1}}
			otherID := value.ID{Valid: true, Bytes: [16]byte{2}}
			s := &responseScheduleSink{sink: &sink{
				candidates: true,
				current: Event{Kind: "evaluate_case_dispatch", CaseID: otherID, SourceAt: now,
					CurrentDispatch: true, Urgency: "urgent", DispatchGeneration: 5},
			}, err: tc.err}
			queue := s.outbox()
			queue.Work = func(ctx context.Context, fn func(context.Context, Delivery) error) error {
				return fn(ctx, s)
			}
			err := queue.Deliver(t.Context(), Lease{ID: otherID, EventID: eventID})
			want := casecontract.ResponseEvaluationSchedule{EventID: eventID, DispatchGeneration: 5, DueAt: now.Add(time.Minute)}
			if !slices.Equal(s.requests, []casecontract.ResponseEvaluationSchedule{want}) || !s.afterObserve ||
				!s.beforeAcknowledge || s.status != tc.status || !errors.Is(err, tc.err) {
				t.Fatalf("dispatch did not schedule through Cases after observing and before acknowledgement: %v", err)
			}
		})
	}
}

func TestSerialOutboxBatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &sink{
			current: Event{Kind: "case_message"},
			leases:  make([]Lease, BatchSize+1),
			pending: []StalledCase{{UpdatedAt: time.Now()}},
		}
		queue := s.outbox()
		work := queue.Work
		deliveries := 0
		queue.Work = func(ctx context.Context, fn func(context.Context, Delivery) error) error {
			if deliveries < BatchSize {
				deliveries++
				// The full batch lasts longer than two lease periods.
				time.Sleep(4 * time.Second)
				if len(s.leases) != BatchSize+1-deliveries || ctx.Err() != nil {
					t.Fatal("waiting work was claimed early or delivery lost its own deadline")
				}
			}
			return work(ctx, fn)
		}
		n, err := queue.Process(t.Context())
		if err != nil || n != BatchSize || deliveries != BatchSize || len(s.leases) != 1 || s.signal != "stalled" {
			t.Fatalf("unexpected sweep: count=%d deliveries=%d remaining=%d signal=%q err=%v", n, deliveries, len(s.leases), s.signal, err)
		}
	})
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
