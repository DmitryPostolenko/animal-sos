package integration

import (
	"context"
	"net/http"
	"testing"
	"time"

	casescontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
)

type signalAckBarrier struct {
	casescontract.OutboxDeliveryOperations
	reached chan struct{}
	proceed <-chan struct{}
}

func (b signalAckBarrier) AcknowledgeCaseJob(ctx context.Context, p casescontract.OutboxAcknowledgement) (bool, error) {
	close(b.reached)
	select {
	case <-b.proceed:
		return b.OutboxDeliveryOperations.AcknowledgeCaseJob(ctx, p)
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func awaitSignalBarrier[T any](t *testing.T, ctx context.Context, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-ctx.Done():
		t.Fatalf("timed out waiting for the signal fixture barrier: %v", ctx.Err())
		var zero T
		return zero
	}
}

func (f caseTestFixture) witnessSignalLock(t *testing.T, ctx context.Context, holder, waiter int32, statement string) {
	t.Helper()
	if holder == waiter {
		t.Fatal("signal contenders share one database session")
	}
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var blocked bool
		if err := f.db.QueryRow(ctx, `SELECT EXISTS(
			SELECT 1 FROM pg_stat_activity WHERE pid=$2::integer
			AND $1::integer=ANY(pg_blocking_pids(pid)) AND wait_event_type='Lock'
			AND strpos(query,$3)>0)`, holder, waiter, statement).Scan(&blocked); err != nil {
			t.Fatalf("could not inspect the actual competing PostgreSQL statement: %v", err)
		}
		if blocked {
			return
		}
		select {
		case <-poll.C:
		case <-ctx.Done():
			t.Fatal("PostgreSQL did not report the expected blocking session and statement")
		}
	}
}

func testOperatorSignalContendedLease(t *testing.T) {
	f := newResponseScheduleFixture(t)
	f.processNotice(t, f.lease)
	job := f.assertAfterSchedule(t, f.due)
	f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "paused"},
		f.candidate.access, newID(t)).want(t, http.StatusOK)
	waiting := f.assertResponseObservation(t, f.item.ID, 1, "waiting_for_acceptance", &f.due)
	old := f.claimNotice(t, job)
	f.exec(t, "UPDATE public.outbox_jobs SET lease_until=clock_timestamp()-interval '1 hour' WHERE id=$1", job)
	expired := f.snapshotJob(t, job)
	f.processNotice(t, old)
	if f.snapshotJob(t, job) != expired || f.operatorSignalRows(t, f.item.ID, "no_candidates") != "[null, null, null]" {
		t.Fatal("expired lease already changed the response job or signal rows")
	}
	lease := f.claimNotice(t, job)
	if lease.LeaseToken == old.LeaseToken || lease.Attempts != 2 {
		t.Fatal("the current token did not replace the expired lease")
	}
	original := f.snapshotJob(t, job)
	f.processNotice(t, old)
	if f.snapshotJob(t, job) != original || f.assertResponseObservation(t, f.item.ID, 1, "waiting_for_acceptance", &f.due) != waiting ||
		f.operatorSignalRows(t, f.item.ID, "no_candidates") != "[null, null, null]" {
		t.Fatal("replaced token changed the current lease, observation or signals")
	}

	ctx, cancel := context.WithTimeout(f.ctx, 4*time.Second)
	defer cancel()
	reached, proceed := make(chan struct{}), make(chan struct{})
	firstPID, secondPID := make(chan int32, 1), make(chan int32, 1)
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)
	go func() {
		firstDone <- notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), func(tx pgx.Tx) casescontract.OutboxDeliveryOperations {
			firstPID <- int32(tx.Conn().PgConn().PID())
			return signalAckBarrier{OutboxDeliveryOperations: cases.WorkerOutboxDelivery(tx), reached: reached, proceed: proceed}
		}, moderation.ProjectionDeliveredMarker()).Deliver(ctx, lease)
	}()
	a := awaitSignalBarrier(t, ctx, firstPID)
	awaitSignalBarrier(t, ctx, reached)
	go func() {
		secondDone <- notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), func(tx pgx.Tx) casescontract.OutboxDeliveryOperations {
			secondPID <- int32(tx.Conn().PgConn().PID())
			return cases.WorkerOutboxDelivery(tx)
		}, moderation.ProjectionDeliveredMarker()).Deliver(ctx, lease)
	}()
	b := awaitSignalBarrier(t, ctx, secondPID)
	f.witnessSignalLock(t, ctx, a, b, "FOR UPDATE OF c FOR SHARE OF r")
	t.Log("PostgreSQL proved second Deliver waits at the Case fence while the first holds the acknowledgement barrier")
	if f.snapshotJob(t, job) != original || f.assertResponseObservation(t, f.item.ID, 1, "waiting_for_acceptance", &f.due) != waiting ||
		f.operatorSignalRows(t, f.item.ID, "no_candidates") != "[null, null, null]" {
		t.Fatal("unacknowledged worker exposed physical writes to a separate database session")
	}
	close(proceed)
	for _, done := range []<-chan error{firstDone, secondDone} {
		if err := awaitSignalBarrier(t, ctx, done); err != nil {
			t.Fatalf("serialized delivery returned an error: %v", err)
		}
	}
	f.assertNoticeJob(t, job, "done", 2, 1)
	newObservation := f.assertResponseObservation(t, f.item.ID, 1, "no_candidates", &f.due)
	f.assertOperatorSignal(t, f.item.ID, f.reporter, "no_candidates")
	f.assertOnlySignalLink(t, f.item.ID, f.reporter.id)
	done, signal := f.snapshotJob(t, job), f.operatorSignalRows(t, f.item.ID, "no_candidates")
	f.processNotice(t, old)
	f.processNotice(t, lease)
	if f.snapshotJob(t, job) != done || f.operatorSignalRows(t, f.item.ID, "no_candidates") != signal ||
		f.assertResponseObservation(t, f.item.ID, 1, "no_candidates", &f.due) != newObservation {
		t.Fatal("spent or replaced token rewrote a committed response result")
	}
}

func (f caseTestFixture) assertOnlySignalLink(t *testing.T, id, reporter string) {
	t.Helper()
	assertCleanupDB(t, f, "signal did not create exactly one correctly linked reporter notice",
		`SELECT (SELECT count(*)=1 AND bool_and(n.recipient_id=$2 AND e.visibility_class='staff')
		FROM public.in_app_notifications n JOIN public.case_events e ON e.id=n.event_id AND e.case_id=n.case_id AND e.type=n.type
		WHERE n.case_id=$1 AND n.type='no_candidates')
		AND (SELECT count(*)=1 FROM public.case_events WHERE case_id=$1 AND type='no_candidates')
		AND (SELECT count(*)=1 FROM public.in_app_notifications WHERE case_id=$1 AND type='no_candidates')`, id, reporter)
}

// Work's argument type is inferred from the existing production adapter. This
// probe calls Signal in two independent real Work transactions, without claiming
// that callers of Deliver can bypass the Case fence.
func signalWork[T interface {
	Signal(context.Context, value.ID, string, time.Time) error
}](
	ctx context.Context, work func(context.Context, func(context.Context, T) error) error,
	id value.ID, due time.Time, barrier func(context.Context) error,
) error {
	return work(ctx, func(ctx context.Context, port T) error {
		if err := port.Signal(ctx, id, "no_candidates", due); err != nil {
			return err
		}
		if barrier != nil {
			return barrier(ctx)
		}
		return nil
	})
}

func testOperatorSignalUniqueContention(t *testing.T) {
	f := newResponseScheduleFixture(t)
	id := value.ParseID(f.item.ID)
	ctx, cancel := context.WithTimeout(f.ctx, 6*time.Second)
	defer cancel()
	firstPID, secondPID := make(chan int32, 1), make(chan int32, 1)
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)
	reached, proceed := make(chan struct{}), make(chan struct{})
	bind := func(ch chan<- int32) func(pgx.Tx) casescontract.OutboxDeliveryOperations {
		return func(tx pgx.Tx) casescontract.OutboxDeliveryOperations {
			ch <- int32(tx.Conn().PgConn().PID())
			return cases.WorkerOutboxDelivery(tx)
		}
	}
	go func() {
		firstDone <- signalWork(ctx, notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), bind(firstPID), moderation.ProjectionDeliveredMarker()).Work, id, f.due, func(ctx context.Context) error {
			close(reached)
			select {
			case <-proceed:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	a := awaitSignalBarrier(t, ctx, firstPID)
	awaitSignalBarrier(t, ctx, reached)
	go func() {
		secondDone <- signalWork(ctx, notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), bind(secondPID), moderation.ProjectionDeliveredMarker()).Work, id, f.due.Add(time.Minute), nil)
	}()
	b := awaitSignalBarrier(t, ctx, secondPID)
	f.witnessSignalLock(t, ctx, a, b, "ON CONFLICT (case_id, dispatch_generation, kind, activity_version)")
	t.Log("PostgreSQL proved independent Signal statements contend on the same task key")
	if f.operatorSignalRows(t, f.item.ID, "no_candidates") != "[null, null, null]" {
		t.Fatal("uncommitted task/event/notice became visible")
	}
	close(proceed)
	for _, done := range []<-chan error{firstDone, secondDone} {
		if err := awaitSignalBarrier(t, ctx, done); err != nil {
			t.Fatalf("contended Signal transaction failed: %v", err)
		}
	}
	f.assertOperatorSignal(t, f.item.ID, f.reporter, "no_candidates")
	f.assertOnlySignalLink(t, f.item.ID, f.reporter.id)
	assertCleanupDB(t, f.caseTestFixture, "loser rewrote the winning deadline or changed the common statement clock",
		`SELECT t.due_at=$2 AND t.created_at=e.created_at FROM public.operator_tasks t
		JOIN public.case_events e ON e.case_id=t.case_id AND e.type=t.kind
		WHERE t.case_id=$1 AND t.kind='no_candidates'`, f.item.ID, f.due)
	assertCleanupDB(t, f.caseTestFixture, "direct adapter signal unexpectedly observed or acknowledged a job",
		`SELECT NOT EXISTS(SELECT 1 FROM public.case_response_observations WHERE case_id=$1)
		AND EXISTS(SELECT 1 FROM public.outbox_jobs WHERE id=$2 AND status='leased' AND attempts=1 AND lease_token=$3)`,
		f.item.ID, f.lease.ID.String(), f.lease.LeaseToken.String())
}
