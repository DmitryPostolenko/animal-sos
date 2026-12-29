package integration

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
)

// Pin only the two SELECT clocks to the same PostgreSQL instant. Both
// predicates, bindings, locks and the signal write run on the real adapters.
type coordinationClock struct {
	pgx.Tx
	reads int
}

func (c *coordinationClock) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	const clock = "statement_timestamp()"
	if strings.Count(query, clock) != 1 {
		return nil, fmt.Errorf("expected a single statement clock per coordination query")
	}
	c.reads++
	return c.Tx.Query(ctx, strings.Replace(query, clock, "transaction_timestamp()", 1), args...)
}

func testCoordinationThresholds(t *testing.T) {
	f := newStalledFixture(t)
	for _, urgency := range []string{"urgent", "standard", "unknown"} {
		s := f.seed(t, 0, func(s *stalledSeed) { s.urgency = urgency })
		for _, windows := range []contract.ResponseThresholds{
			{Urgent: 15 * time.Minute, Standard: time.Hour},
			{Urgent: fixtureUrgentStallWindow, Standard: fixtureStandardStallWindow},
		} {
			window := windows.Standard
			if urgency == "urgent" {
				window = windows.Urgent
			}
			for _, delta := range []time.Duration{-time.Microsecond, 0, time.Microsecond} {
				t.Run(fmt.Sprintf("%s/%s/%s", urgency, window, delta), func(t *testing.T) {
					f.checkCoordinationBoundary(t, s, windows, window+delta, delta >= 0)
				})
			}
		}
	}
}

func (f stalledFixture) checkCoordinationBoundary(t *testing.T, s stalledSeed, windows contract.ResponseThresholds, age time.Duration, due bool) {
	t.Helper()
	ctx := t.Context()
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `UPDATE public.cases SET updated_at=transaction_timestamp()-$2::bigint*interval '1 microsecond' WHERE id=$1`, s.id, age.Microseconds()); err != nil {
		t.Fatal(err)
	}
	clock := &coordinationClock{Tx: tx}
	region := value.ParseID(s.region)
	reader := cases.StaffCases(clock, windows).Reader(false, []value.ID{region})
	page, err := reader.Queue(ctx, contract.StaffQueueFilter{RegionID: region, Stale: true}, value.ID{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	listed := false
	for _, item := range page {
		if item.ID.String() == s.id && item.Stale {
			listed = true
		}
	}
	if err = cases.WorkerOutboxDelivery(clock).SweepStalledCases(ctx, contract.StalledSweep{UrgentWindow: windows.Urgent, StandardWindow: windows.Standard, Limit: 16}); err != nil {
		t.Fatal(err)
	}
	var signaled bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.operator_tasks WHERE case_id=$1 AND kind='stalled')`, s.id).Scan(&signaled)
	if err != nil {
		t.Fatal(err)
	}
	if clock.reads != 2 || listed != due || signaled != due {
		t.Fatalf("clock reads=%d, listed=%t, signaled=%t, expected both due=%t", clock.reads, listed, signaled, due)
	}
}

func configuredWindow(t *testing.T, urgency string) time.Duration {
	t.Helper()
	minutes, err := strconv.Atoi(os.Getenv(strings.ToUpper(urgency) + "_NO_RESPONSE_MINUTES"))
	if err != nil || minutes < 1 || minutes > 1440 {
		t.Fatal("expected the shared Compose thresholds")
	}
	return time.Duration(minutes) * time.Minute
}

// Exercise the unmodified statement clock and API composition independently.
// Open unassigned cases are eligible for the staff filter but not the sweep.
func testStaffQueueWindows(t *testing.T) {
	f := newStalledFixture(t)
	admin, staff := f.moderationStaff(t)
	want := map[string]bool{}
	for _, urgency := range []string{"urgent", "standard"} {
		window := configuredWindow(t, urgency)
		for _, delta := range []time.Duration{-30 * time.Second, 30 * time.Second} {
			row := f.seed(t, window+delta, func(s *stalledSeed) {
				s.urgency = urgency
				s.status = "open"
				s.assignment = ""
			})
			if delta > 0 {
				want[row.id] = true
			}
		}
	}
	page := decode[casePage[caseObject]](t, admin.staff(http.MethodGet, "/cases?stale=true&region_id="+f.regionID, nil, staff, ""), http.StatusOK)
	for _, row := range page.Items {
		id := caseString(row, "id")
		if !want[id] || string(row["stale"]) != "true" {
			t.Fatal("unexpected stale case under configured API thresholds")
		}
		delete(want, id)
	}
	if len(want) != 0 {
		t.Fatal("missing stale case under configured API thresholds")
	}
}
