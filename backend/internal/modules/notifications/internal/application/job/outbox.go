package job

import (
	"context"
	"errors"
	"time"

	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const (
	BatchSize    = 16
	maxAttempts  = domain.MaxAttempts
	leaseSeconds = 30
)

var ErrLeaseLost = errors.New("notification lease expired")

// Claim only inbox work. Staff reviews and operator handoffs have their own consumers.
var inboxJobKinds = []string{
	"evaluate_case_dispatch", "evaluate_case_response", "case_assigned", "case_assignment_released", "case_message",
	"case_progress", "case_location_changed", "case_updated", "case_completed", "case_cancelled",
}

type Lease = casecontract.OutboxLease

type Event struct {
	Kind, EventType, Urgency                     string
	CaseID                                       value.ID
	DispatchGeneration                           int32
	Evaluated, ResponseSignaled, CurrentDispatch bool
	SourceAt                                     time.Time
	DueAt                                        *time.Time
}

type Queue interface {
	Moderation(ctx context.Context, limit int) (int, error)
}

type Delivery interface {
	Responses
	casecontract.OutboxAcknowledger
	Event(context.Context, Lease) (Event, error)
	Notify(context.Context, value.ID, string) (bool, error)
}

type Outbox struct {
	Claimer    casecontract.OutboxClaimer
	Retrier    casecontract.OutboxRetrier
	Queue      Queue
	Work       application.Work[Delivery]
	Thresholds ResponseThresholds
}

func (s Outbox) Claim(ctx context.Context, limit int32) ([]Lease, error) {
	return s.Claimer.ClaimCaseJobs(ctx, casecontract.OutboxClaim{
		Kinds: inboxJobKinds, BatchSize: min(max(limit, 0), BatchSize),
		MaxAttempts: maxAttempts, LeaseSeconds: leaseSeconds,
	})
}

func (s Outbox) Moderation(ctx context.Context) (int, error) {
	return s.Queue.Moderation(ctx, BatchSize)
}

// A serial worker must be ready to deliver before spending a lease attempt.
// Bound the sweep so stalled cases and moderation also get a turn under load.
func (s Outbox) Process(ctx context.Context) (int, error) {
	var batchErr error
	count := 0
	for count < BatchSize && ctx.Err() == nil {
		items, err := s.Claim(ctx, 1)
		if err != nil {
			batchErr = errors.Join(batchErr, err)
			break
		}
		if len(items) == 0 {
			break
		}
		item := items[0]
		count++
		if ctx.Err() != nil {
			break
		}
		if err := s.Deliver(ctx, item); err != nil {
			if ctx.Err() != nil {
				batchErr = errors.Join(batchErr, err)
				break
			}
			retryErr := s.Retrier.RetryCaseJob(ctx, casecontract.OutboxRetry{
				JobID: item.ID, LeaseToken: item.LeaseToken, MaxAttempts: maxAttempts,
				DelayMillis: domain.RetryDelayMillis(item.ID.Bytes, item.Attempts),
			})
			batchErr = errors.Join(batchErr, err, retryErr)
		}
	}
	if err := ctx.Err(); err != nil {
		return count, errors.Join(batchErr, err)
	}
	return count, errors.Join(batchErr, s.Stalled(ctx))
}

func (s Outbox) Deliver(ctx context.Context, item Lease) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := s.Work(ctx, func(ctx context.Context, r Delivery) error {
		event, err := r.Event(ctx, item)
		if err != nil {
			return err
		}
		current, err := s.deliver(ctx, r, item, event)
		if err != nil {
			return err
		}
		outcome := casecontract.OutboxDone
		if !current {
			outcome = casecontract.OutboxSuperseded
		}
		done, err := r.AcknowledgeCaseJob(ctx, casecontract.OutboxAcknowledgement{
			JobID: item.ID, LeaseToken: item.LeaseToken, Outcome: outcome,
		})
		if err != nil {
			return err
		}
		if !done {
			return ErrLeaseLost
		}
		return nil
	})
	if errors.Is(err, ErrLeaseLost) {
		return nil
	}
	return err
}

func (s Outbox) deliver(ctx context.Context, r Delivery, item Lease, event Event) (bool, error) {

	switch event.Kind {
	case "evaluate_case_dispatch":
		if !event.CurrentDispatch {
			return false, nil
		}
		if event.Evaluated {
			return true, nil
		}
		return true, s.dispatch(ctx, r, item.EventID, event)
	case "evaluate_case_response":
		if !event.CurrentDispatch || event.DueAt == nil {
			return false, nil
		}
		// A restored acknowledged job cannot issue a second, different signal if eligibility changed later.
		if event.ResponseSignaled {
			return true, nil
		}
		return true, evaluate(ctx, r, event)
	}

	noticeType := "case_status_changed"
	switch event.Kind {
	case "case_assigned":
		noticeType = "responder_assigned"
	case "case_assignment_released":
		noticeType = "responder_released"
	case "case_message":
		noticeType = "case_message_received"
	case "case_location_changed":
		noticeType = "case_location_changed"
	}
	return r.Notify(ctx, item.ID, noticeType)
}
