package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type queueDesk struct {
	desk
	reads    int
	allowed  int64
	resolved bool
	requeued int
}

func (d *queueDesk) Jobs() notices.Jobs { return d }
func (d *queueDesk) TaskPage(context.Context, TaskPageParams) ([]OperatorTask, error) {
	return []OperatorTask{{ID: testID(4)}}, nil
}

func (d *queueDesk) LockTask(context.Context, value.ID, bool, []value.ID) (OperatorTask, error) {
	return OperatorTask{ID: testID(4), RegionID: testID(2), State: "open"}, nil
}

func (d *queueDesk) ResolveTask(context.Context, value.ID) error { d.resolved = true; return nil }
func (d *queueDesk) Operations(context.Context, bool, []value.ID, value.ID) (notices.QueueHealth, error) {
	d.reads++
	return notices.QueueHealth{FailedJobs: 1}, nil
}

func (d *queueDesk) JobPage(context.Context, notices.StaffJobPageParams) ([]notices.JobSummary, error) {
	return []notices.JobSummary{{ID: testID(5)}}, nil
}

func (d *queueDesk) JobSource(context.Context, value.ID, bool, []value.ID) (notices.StaffJobSourceResult, error) {
	return notices.StaffJobSourceResult{Source: "outbox", CaseID: testID(6)}, nil
}

func (d *queueDesk) LockJobCase(context.Context, value.ID, bool, []value.ID) (value.ID, error) {
	return testID(2), nil
}

func (d *queueDesk) Requeue(context.Context, value.ID, string, value.ID) (int64, error) {
	d.requeued++
	return d.allowed, nil
}

func (d *queueDesk) JobDetail(context.Context, value.ID, string, bool, []value.ID) (notices.JobSummary, error) {
	return notices.JobSummary{ID: testID(5)}, nil
}

func TestNotificationAdvisory(t *testing.T) {
	observed := time.Date(2026, 12, 14, 12, 0, 0, 0, time.FixedZone("DEMO", 7200))
	for _, tt := range []struct {
		name    string
		jobs    int64
		age     time.Duration
		seconds int64
		warning bool
	}{
		{"empty", 0, 0, 0, false},
		{"due now", 1, 0, 0, false},
		{"below both", 19, time.Minute - time.Microsecond, 59, false},
		{"at depth", 20, 0, 0, true},
		{"at age", 1, time.Minute, 60, true},
		{"above both", 21, 2 * time.Minute, 120, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			other := observed.Add(-time.Hour)
			q := notices.QueueHealth{
				ObservedAt: observed, DueNotificationJobs: tt.jobs,
				FailedJobs: 30, UndeliveredNotifications: 50, OldestPendingJobDueAt: &other,
			}
			if tt.jobs > 0 {
				due := observed.Add(-tt.age)
				q.OldestDueNotificationAt = &due
			}
			got := notificationAdvisory(q)
			if got.ObservedAt != observed.UTC() || got.DueJobs != tt.jobs || got.OldestOverdueSeconds != tt.seconds ||
				got.WarningJobs != 20 || got.WarningSeconds != 60 || got.Warning != tt.warning {
				t.Fatalf("wrong notification advisory: %+v", got)
			}
		})
	}
}

func TestStaffOperationsRequireCurrentAuditedScope(t *testing.T) {
	d := &queueDesk{desk: desk{regional: true}}
	s := Operations{Access: testAccess(), Work: inMemory[OperationsStore](d)}
	read := func(c Credentials, region value.ID, want error) {
		t.Helper()
		summary, err := s.OperationsSummary(t.Context(), c, directoryFilters{RegionID: region})
		if !errors.Is(err, want) || (want != nil && summary != (operationsSummary{})) {
			t.Fatalf("unexpected operations result for error %v: %v", want, err)
		}
	}
	read(Credentials{}, testID(2), errAuthRequired)
	read(signedIn(), testID(9), errAccessDenied)
	if d.reads != 0 || d.actions() != "deny_access" {
		t.Fatal("unauthorized request reached the queue or bypassed the denial audit")
	}
	read(signedIn(), testID(2), nil)
	if d.reads != 1 || d.actions() != "deny_access,read_private" || d.audit[1].RegionID != testID(2) {
		t.Fatal("the regional summary did not produce a scoped read audit")
	}
	d.failAudit = errors.New("DEMO audit unavailable")
	read(signedIn(), testID(2), d.failAudit)
}

func TestStaffQueues(t *testing.T) {
	d := &queueDesk{}
	s := Operations{Access: testAccess(), Work: inMemory[OperationsStore](d)}
	ctx, c := t.Context(), signedIn()
	if page, err := s.ListTasks(ctx, c, ""); err != nil || len(page.Items) != 1 {
		t.Fatal(err)
	}
	if _, err := s.UpdateQueue(ctx, c, testID(4), "operator_task", "reason", request("resolve")); err != nil || !d.resolved {
		t.Fatal(err)
	}
	if page, err := s.ListJobs(ctx, c, ""); err != nil || len(page.Items) != 1 {
		t.Fatal(err)
	}
	if stats, err := s.OperationsSummary(ctx, c, directoryFilters{}); err != nil || stats.FailedJobs != 1 {
		t.Fatal(err)
	}
	run := func() error {
		_, err := s.UpdateQueue(ctx, c, testID(5), "job", "reason", request("requeue"))
		return err
	}
	if err := run(); err != errJobNotRetryable {
		t.Fatal(err)
	}
	d.allowed = 1
	for range 2 {
		if err := run(); err != nil {
			t.Fatal(err)
		}
	}
	if d.requeued != 2 || !strings.HasSuffix(d.actions(), "requeue") {
		t.Fatal("duplicate requeue", d.actions())
	}
}
