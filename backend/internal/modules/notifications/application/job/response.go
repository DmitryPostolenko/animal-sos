package job

import (
	"context"
	"time"

	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ResponseThresholds struct {
	Urgent, Standard time.Duration
}

type Responses interface {
	casecontract.CandidateDispatchRecorder
	casecontract.ResponseDeadlineEvaluator
	casecontract.EmptyDispatchRecorder
	Dispatch(ctx context.Context, event, id value.ID, kind string) (bool, error)
	Signal(ctx context.Context, id value.ID, kind string, due time.Time) error
	casecontract.StalledSweepRecorder
}

func (s Outbox) dispatch(ctx context.Context, r Responses, eventID value.ID, event Event) error {
	notice := "eligible_case_opened"
	if event.EventType == "assignment_released" || event.EventType == "reopened" {
		notice = "eligible_case_reopened"
	}
	candidates, err := r.Dispatch(ctx, eventID, event.CaseID, notice)
	if err != nil {
		return err
	}
	if !candidates {
		return r.RecordEmptyDispatch(ctx, casecontract.EmptyDispatch{
			CaseID: event.CaseID, DispatchGeneration: event.DispatchGeneration, SourceAt: event.SourceAt,
		})
	}
	return r.RecordCandidateDispatch(ctx, casecontract.CandidateDispatch{
		CaseID: event.CaseID, EventID: eventID, DispatchGeneration: event.DispatchGeneration,
		SourceAt: event.SourceAt, Urgency: event.Urgency,
		UrgentWindow: s.Thresholds.Urgent, StandardWindow: s.Thresholds.Standard,
	})
}

func (s Outbox) Stalled(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.Work(ctx, func(ctx context.Context, r Delivery) error {
		return r.SweepStalledCases(ctx, casecontract.StalledSweep{
			UrgentWindow: s.Thresholds.Urgent, StandardWindow: s.Thresholds.Standard, Limit: BatchSize,
		})
	})
}
