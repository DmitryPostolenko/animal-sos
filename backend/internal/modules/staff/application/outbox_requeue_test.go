package application

import (
	"context"
	"errors"
	"slices"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type requeueOwnerDesk struct {
	queueDesk
	source        string
	trace         []string
	caseWrites    []cases.OutboxRequeue
	pushWrites    []value.ID
	writeError    error
	changedRows   int64
	caseLockError error
	caseless      bool
}

func (d *requeueOwnerDesk) Jobs() notices.Jobs               { return d }
func (d *requeueOwnerDesk) CaseOutbox() cases.OutboxRequeuer { return d }
func (d *requeueOwnerDesk) JobSource(context.Context, value.ID, bool, []value.ID) (notices.StaffJobSourceResult, error) {
	d.trace = append(d.trace, "scoped DB source")
	job := notices.StaffJobSourceResult{Source: d.source}
	if !d.caseless {
		job.CaseID = testID(6)
	}
	return job, nil
}
func (d *requeueOwnerDesk) LockJobCase(context.Context, value.ID, bool, []value.ID) (value.ID, error) {
	d.trace = append(d.trace, "parent share lock")
	return testID(2), d.caseLockError
}
func (d *requeueOwnerDesk) ReadRequest(ctx context.Context, actor value.ID, op string, key []byte) (ReadRequestResult, error) {
	d.trace = append(d.trace, "receipt lookup")
	return d.queueDesk.ReadRequest(ctx, actor, op, key)
}
func (d *requeueOwnerDesk) RequeueCaseJob(_ context.Context, p cases.OutboxRequeue) (int64, error) {
	d.trace = append(d.trace, "case writer")
	d.caseWrites = append(d.caseWrites, p)
	return d.changedRows, d.writeError
}
func (d *requeueOwnerDesk) RequeuePush(_ context.Context, id value.ID) (int64, error) {
	d.trace = append(d.trace, "delivery writer")
	d.pushWrites = append(d.pushWrites, id)
	return d.changedRows, d.writeError
}
func (d *requeueOwnerDesk) JobDetail(_ context.Context, id value.ID, source string, _ bool, _ []value.ID) (notices.JobSummary, error) {
	d.trace = append(d.trace, "current projection: "+source)
	return notices.JobSummary{ID: id, Kind: "notification_delivery", State: "ready"}, nil
}
func (d *requeueOwnerDesk) RecordRequest(ctx context.Context, r RecordRequestParams) error {
	d.trace = append(d.trace, "receipt write")
	return d.queueDesk.RecordRequest(ctx, r)
}
func (d *requeueOwnerDesk) RecordAudit(ctx context.Context, event RecordAuditParams) error {
	d.trace = append(d.trace, "audit")
	return d.queueDesk.RecordAudit(ctx, event)
}

func TestRequeueSelectsTheCurrentJobOwner(t *testing.T) {
	ctx, actor, id := t.Context(), signedIn(), testID(5)
	key := request("requeue_job")
	beforeWriter := []string{"scoped DB source", "parent share lock", "receipt lookup"}
	for _, tc := range []struct {
		source, writer string
		cases          []cases.OutboxRequeue
		push           []value.ID
	}{
		{source: "outbox", writer: "case writer", cases: []cases.OutboxRequeue{{JobID: id, CaseID: testID(6)}}},
		{source: "push", writer: "delivery writer", push: []value.ID{id}},
	} {
		t.Run(tc.source, func(t *testing.T) {
			d := &requeueOwnerDesk{source: tc.source, changedRows: 1}
			s := Operations{Access: testAccess(), Work: inMemory[OperationsStore](d)}
			update := func() (any, error) { return s.UpdateQueue(ctx, actor, id, "job", "reason", key) }
			project := "current projection: " + tc.source
			want := append(slices.Clone(beforeWriter), tc.writer, project, "receipt write", "audit")
			got, err := update()
			if err != nil || got != (notices.JobSummary{ID: id, Kind: "notification_delivery", State: "ready"}) ||
				!slices.Equal(d.trace, want) || !slices.Equal(d.caseWrites, tc.cases) || !slices.Equal(d.pushWrites, tc.push) ||
				d.receipt == nil || d.receipt.ResultID != id || d.actions() != "requeue" {
				t.Fatalf("scoped DB source picked the wrong owner or order: trace %v, err %v", d.trace, err)
			}
			d.trace = nil
			if _, err := update(); err != nil || !slices.Equal(d.trace, append(slices.Clone(beforeWriter), project)) ||
				!slices.Equal(d.caseWrites, tc.cases) || !slices.Equal(d.pushWrites, tc.push) || d.actions() != "requeue" {
				t.Fatalf("replay called a writer or failed to read the same source: trace %v, err %v", d.trace, err)
			}
		})
	}
}

func TestCaseOutboxRetryRequiresExactlyOneUpdatedRow(t *testing.T) {
	fault := errors.New("case outbox writer unavailable")
	for _, tc := range []struct {
		name string
		rows int64
		err  error
		want error
	}{
		{"no eligible job", 0, nil, errJobNotRetryable},
		{"more than one job", 2, nil, errJobNotRetryable},
		{"technical failure", 0, fault, fault},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &requeueOwnerDesk{source: "outbox", changedRows: tc.rows, writeError: tc.err}
			s := Operations{Access: testAccess(), Work: inMemory[OperationsStore](d)}
			_, err := s.UpdateQueue(t.Context(), signedIn(), testID(5), "job", "reason", request("requeue_job"))
			want := []string{"scoped DB source", "parent share lock", "receipt lookup", "case writer"}
			if err != tc.want || !slices.Equal(d.trace, want) || d.receipt != nil || len(d.audit) != 0 {
				t.Fatalf("invalid owner result reached projection, receipt or audit: trace %v, err %v", d.trace, err)
			}
		})
	}
}

func TestRetryParentScopeAndCaselessJob(t *testing.T) {
	t.Run("current case scope is required before replay", func(t *testing.T) {
		d := &requeueOwnerDesk{source: "outbox", changedRows: 1}
		s := Operations{Access: testAccess(), Work: inMemory[OperationsStore](d)}
		ctx, actor, id, key := t.Context(), signedIn(), testID(5), request("requeue_job")
		if _, err := s.UpdateQueue(ctx, actor, id, "job", "reason", key); err != nil {
			t.Fatal(err)
		}
		record := d.receipt
		d.caseLockError, d.trace = value.ErrMissing, nil
		_, err := s.UpdateQueue(ctx, actor, id, "job", "reason", key)
		want := []string{"scoped DB source", "parent share lock", "audit"}
		if err != ErrStaffNotFound || !slices.Equal(d.trace, want) || d.receipt != record ||
			len(d.caseWrites) != 1 || d.actions() != "requeue,deny_access" {
			t.Fatalf("current case scope must deny before receipt access: %v, %v, %s", err, d.trace, d.actions())
		}
	})
	t.Run("caseless push retains its original route", func(t *testing.T) {
		d := &requeueOwnerDesk{source: "push", changedRows: 1, caseless: true}
		s := Operations{Access: testAccess(), Work: inMemory[OperationsStore](d)}
		_, err := s.UpdateQueue(t.Context(), signedIn(), testID(5), "job", "reason", request("requeue_job"))
		want := []string{"scoped DB source", "receipt lookup", "delivery writer", "current projection: push", "receipt write", "audit"}
		if err != nil || !slices.Equal(d.trace, want) {
			t.Fatalf("caseless retry unexpectedly locked a case or used a different route: %v, %v", err, d.trace)
		}
	})
}
