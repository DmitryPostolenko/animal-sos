package integration

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
)

func (f caseTestFixture) testFencedCaseJobLockOrder(t *testing.T) {
	chat := f.assignedChat(t)
	jobID := chat.queueMessageNotice(t, chat.reporter)
	lease := f.claimNotice(t, jobID)
	ctx, cancel := context.WithCancel(f.ctx)
	defer cancel()

	started := make(chan int32, 1)
	replied := make(chan error, 1)
	bind := func(tx pgx.Tx) casecontract.OutboxDeliveryOperations {
		// Identify the actual delivery session without running an extra SQL statement.
		started <- int32(tx.Conn().PgConn().PID())
		return cases.WorkerOutboxDelivery(tx)
	}
	err := pgx.BeginFunc(ctx, f.db, func(holder pgx.Tx) error {
		if _, err := holder.Exec(ctx, "SELECT id FROM public.cases WHERE id = $1 FOR UPDATE", chat.item.ID); err != nil {
			return err
		}
		holderPID := int32(holder.Conn().PgConn().PID())
		go func() {
			replied <- notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), bind, moderation.ProjectionDeliveredMarker()).Deliver(ctx, lease)
		}()

		wait, stop := context.WithTimeout(ctx, 3*time.Second)
		defer stop()
		var workerPID int32
		select {
		case workerPID = <-started:
		case err := <-replied:
			return fmt.Errorf("delivery stopped before binding its session: %v", err)
		case <-wait.Done():
			return wait.Err()
		}
		poll := time.NewTicker(10 * time.Millisecond)
		defer poll.Stop()
		for {
			var blocked bool
			if err := f.db.QueryRow(wait,
				"SELECT $1::integer = ANY(pg_blocking_pids($2::integer))", holderPID, workerPID).Scan(&blocked); err != nil {
				return err
			}
			if blocked {
				break
			}
			select {
			case <-poll.C:
			case err := <-replied:
				return fmt.Errorf("delivery bypassed the held case lock: %v", err)
			case <-wait.Done():
				return errors.New("PostgreSQL did not report the worker waiting on the case holder")
			}
		}

		// The holder still owns the case lock. A worker that locked the job
		// first would make this NOWAIT probe fail on that exact row.
		var id string
		if err := holder.QueryRow(wait, "SELECT id::text FROM public.outbox_jobs WHERE id = $1 FOR UPDATE NOWAIT", jobID).
			Scan(&id); err != nil || id != jobID {
			return fmt.Errorf("job was not freely lockable while its delivery waited on the case: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("could not witness the case statement before the job lock: %v", err)
	}
	select {
	case err := <-replied:
		if err != nil {
			t.Fatalf("delivery failed after both locks were released: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("delivery did not finish after releasing the case and job locks")
	}
	f.assertNoticeJob(t, jobID, "done", 1, 1)
	page := assertInbox(t, f.inbox(chat.assignee.access, ""), f.noticeID(t, jobID, chat.assignee.id))
	assertInboxCase(t, page.Items[0], "case_message_received", chat.item.ID)
}

func (f caseTestFixture) testFencedCaseJobEventMiss(t *testing.T) {
	chat := f.assignedChat(t)
	id := chat.queueMessageNotice(t, chat.reporter)
	otherID := chat.queueMessageNotice(t, chat.reporter)
	lease := f.claimNotice(t, id)
	other := f.claimNotice(t, otherID)
	if lease.EventID == other.EventID {
		t.Fatal("fixture should supply two distinct real events")
	}
	outbox := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker())
	for _, eventID := range []value.ID{value.ParseID(newID(t)), other.EventID} {
		fenced := lease
		fenced.EventID = eventID
		if err := outbox.Deliver(f.ctx, fenced); err != nil {
			t.Fatalf("event fence miss was not benign: %v", err)
		}
		f.assertNoticeJob(t, id, "leased", 1, 0)
		f.assertNoticeJob(t, otherID, "leased", 1, 0)
		assertInbox(t, f.inbox(chat.assignee.access, ""))
	}
	f.processNotice(t, lease)
	f.processNotice(t, other)
	f.assertNoticeJob(t, id, "done", 1, 1)
	f.assertNoticeJob(t, otherID, "done", 1, 1)
}
