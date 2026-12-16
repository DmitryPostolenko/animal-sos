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
	empty                 []casecontract.EmptyDispatch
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
func (s *sink) ObserveCaseResponse(_ context.Context, p casecontract.ResponseObservation) error {
	s.observations++
	s.kind = p.State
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
func (s *sink) RecordEmptyDispatch(_ context.Context, p casecontract.EmptyDispatch) error {
	s.empty = append(s.empty, p)
	return nil
}
func (*sink) EvaluateCaseResponseDeadline(context.Context, casecontract.ResponseDeadline) (bool, error) {
	return true, nil
}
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

type responseObservationSink struct {
	*sink
	received []casecontract.ResponseObservation
	err      error
}

func (s *responseObservationSink) ObserveCaseResponse(_ context.Context, p casecontract.ResponseObservation) error {
	s.received = append(s.received, p)
	return s.err
}

func TestOutboxObservesResponseThroughCases(t *testing.T) {
	base := time.Unix(100, 0)
	due := base.Add(time.Minute)
	failed := errors.New("synthetic failed observation")
	for _, tc := range []struct {
		name, state, signal string
		candidates          bool
		wantDue             *time.Time
		err                 error
	}{
		{"waiting uses the dispatch deadline", "waiting_for_acceptance", "", true, &due, nil},
		{"failed positive observation skips scheduling and acknowledgement", "waiting_for_acceptance", "", true, &due, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			caseID := value.ID{Valid: true, Bytes: [16]byte{1}}
			eventID := value.ID{Valid: true, Bytes: [16]byte{2}}
			s := &responseObservationSink{sink: &sink{
				candidates: tc.candidates,
				current: Event{Kind: "evaluate_case_dispatch", CaseID: caseID, SourceAt: base, CurrentDispatch: true,
					Urgency: "urgent", DispatchGeneration: 5},
			}, err: tc.err}
			queue := s.outbox()
			queue.Work = func(ctx context.Context, fn func(context.Context, Delivery) error) error {
				return fn(ctx, s)
			}
			err := queue.Deliver(t.Context(), Lease{EventID: eventID})
			if tc.state == "" {
				if len(s.received) != 0 {
					t.Fatal("retained candidate unexpectedly wrote an observation")
				}
			} else {
				if len(s.received) != 1 {
					t.Fatal("worker did not record the observation through Cases")
				}
				got := s.received[0]
				if got.CaseID != caseID || got.DispatchGeneration != 5 || got.State != tc.state ||
					(got.DueAt == nil) != (tc.wantDue == nil) || (got.DueAt != nil && !got.DueAt.Equal(*tc.wantDue)) {
					t.Fatalf("worker changed the case, generation, state or nullable deadline: %+v", got)
				}
			}
			wantStatus := "done"
			if tc.err != nil {
				wantStatus = ""
			}
			if !errors.Is(err, tc.err) || s.status != wantStatus || s.signal != tc.signal {
				t.Fatalf("observation changed the original signaling and acknowledgement flow: %v", err)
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

func (s *responseScheduleSink) ObserveCaseResponse(ctx context.Context, p casecontract.ResponseObservation) error {
	if p.DueAt != nil {
		s.observedDue = *p.DueAt
	}
	return s.sink.ObserveCaseResponse(ctx, p)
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
	if len(s.empty) != 1 || !s.empty[0].SourceAt.Equal(now) || s.status != "done" {
		t.Fatal("no-candidate escalation delayed")
	}
	s.candidates = true
	run()
	if s.kind != "waiting_for_acceptance" || !s.due.Equal(now.Add(time.Minute)) || s.signal != "" {
		t.Fatal("urgent deadline changed")
	}
	s.current.Evaluated = true
	run()
	if s.observations != 1 || len(s.empty) != 1 {
		t.Fatal("re-evaluated a restored dispatch")
	}
	s.pending = []StalledCase{{UpdatedAt: now}}
	if err := queue.Stalled(t.Context()); err != nil || s.signal != "stalled" || !s.due.Equal(now.Add(time.Hour)) {
		t.Fatal("stalled case deadline changed")
	}
}

type deadlineRouteSink struct {
	*sink
	calls   int
	input   casecontract.ResponseDeadline
	applied bool
	err     error
}

func (s *deadlineRouteSink) EvaluateCaseResponseDeadline(_ context.Context, input casecontract.ResponseDeadline) (bool, error) {
	s.calls++
	s.input = input
	return s.applied, s.err
}

func TestResponseDeadlineDelegatesOnlyCurrentUnsignaledJobs(t *testing.T) {
	due := time.Unix(100, 0)
	failed := errors.New("response deadline failed")
	id := value.ID{Valid: true, Bytes: [16]byte{1}}
	for _, tc := range []struct {
		name, ack                  string
		current, signaled, applied bool
		due                        *time.Time
		calls                      int
		err                        error
	}{
		{"stale", "superseded", false, false, false, &due, 0, nil},
		{"missing due", "superseded", true, false, false, nil, 0, nil},
		{"already signaled", "done", true, true, false, &due, 0, nil},
		{"current", "done", true, false, true, &due, 1, nil},
		{"missing fenced read", "", true, false, false, &due, 1, nil},
		{"technical error", "", true, false, false, &due, 1, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &deadlineRouteSink{sink: &sink{current: Event{
				Kind: "evaluate_case_response", CaseID: id, DispatchGeneration: 5,
				CurrentDispatch: tc.current, DueAt: tc.due, ResponseSignaled: tc.signaled,
			}}, applied: tc.applied, err: tc.err}
			queue := s.outbox()
			queue.Work = func(ctx context.Context, run func(context.Context, Delivery) error) error { return run(ctx, s) }
			if err := queue.Deliver(t.Context(), Lease{}); !errors.Is(err, tc.err) || s.calls != tc.calls || s.status != tc.ack {
				t.Fatalf("calls = %d; ack = %q; error = %v", s.calls, s.status, err)
			}
			if s.calls == 1 && s.input != (casecontract.ResponseDeadline{CaseID: id, DispatchGeneration: 5, DueAt: due}) {
				t.Fatalf("changed deadline input: %+v", s.input)
			}
		})
	}
}

type emptyRouteSink struct {
	*sink
	failure, dispatchFailure error
	calls                    []string
}

func (s *emptyRouteSink) Dispatch(ctx context.Context, event, caseID value.ID, kind string) (bool, error) {
	s.calls = append(s.calls, "dispatch")
	if s.dispatchFailure != nil {
		return false, s.dispatchFailure
	}
	return s.sink.Dispatch(ctx, event, caseID, kind)
}

func (s *emptyRouteSink) RecordEmptyDispatch(ctx context.Context, input casecontract.EmptyDispatch) error {
	s.calls = append(s.calls, "empty")
	if err := s.sink.RecordEmptyDispatch(ctx, input); err != nil {
		return err
	}
	return s.failure
}

func (s *emptyRouteSink) AcknowledgeCaseJob(ctx context.Context, input casecontract.OutboxAcknowledgement) (bool, error) {
	s.calls = append(s.calls, "ack")
	return s.sink.AcknowledgeCaseJob(ctx, input)
}

func TestOutboxDelegatesOnlyEmptyDispatch(t *testing.T) {
	failed := errors.New("synthetic failure")
	expected := casecontract.EmptyDispatch{CaseID: value.ID{Valid: true, Bytes: [16]byte{1}}, DispatchGeneration: 5, SourceAt: time.Unix(100, 0)}
	for _, tc := range []struct {
		name, ack               string
		candidates              bool
		dispatchErr, commandErr error
		want                    []string
	}{
		{"empty", "done", false, nil, nil, []string{"dispatch", "empty", "ack"}},
		{"candidate", "done", true, nil, nil, []string{"dispatch", "ack"}},
		{"command error", "", false, nil, failed, []string{"dispatch", "empty"}},
		{"dispatch error", "", false, failed, nil, []string{"dispatch"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &emptyRouteSink{sink: &sink{candidates: tc.candidates, current: Event{
				Kind: "evaluate_case_dispatch", CaseID: expected.CaseID, DispatchGeneration: expected.DispatchGeneration,
				SourceAt: expected.SourceAt, CurrentDispatch: true,
			}}, failure: tc.commandErr, dispatchFailure: tc.dispatchErr}
			queue := s.outbox()
			queue.Work = func(ctx context.Context, run func(context.Context, Delivery) error) error { return run(ctx, s) }
			wantErr := tc.dispatchErr
			if wantErr == nil {
				wantErr = tc.commandErr
			}
			if err := queue.Deliver(t.Context(), Lease{}); !errors.Is(err, wantErr) {
				t.Fatalf("dispatch error = %v, want %v", err, wantErr)
			}
			if !slices.Equal(s.calls, tc.want) || s.status != tc.ack {
				t.Fatalf("order=%v, acknowledgement=%q", s.calls, s.status)
			}
			if slices.Contains(tc.want, "empty") && (len(s.empty) != 1 || s.empty[0] != expected || s.observations != 0 || s.signal != "") {
				t.Fatalf("empty dispatch changed the source or bypassed Cases: %+v", s.empty)
			}
		})
	}
}
