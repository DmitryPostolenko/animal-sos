package application

import (
	"context"
	"strings"
	"testing"

	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type queueDesk struct {
	desk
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
