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

func (t ResponseThresholds) deadline(from time.Time, urgency string) time.Time {
	if urgency == "urgent" {
		return from.Add(t.Urgent)
	}
	return from.Add(t.Standard)
}

type StalledCase struct {
	ID        value.ID
	UpdatedAt time.Time
	Urgency   string
}

type Responses interface {
	casecontract.ResponseEvaluationScheduler
	casecontract.ResponseObserver
	Dispatch(ctx context.Context, event, id value.ID, kind string) (bool, error)
	Signal(ctx context.Context, id value.ID, kind string, due time.Time) error
	Candidates(ctx context.Context, id value.ID) (bool, error)
	Stalled(context.Context, ResponseThresholds, int32) ([]StalledCase, error)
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
		if err = r.ObserveCaseResponse(ctx, casecontract.ResponseObservation{
			CaseID: event.CaseID, DispatchGeneration: event.DispatchGeneration, State: "no_candidates",
		}); err != nil {
			return err
		}
		return r.Signal(ctx, event.CaseID, "no_candidates", event.SourceAt)
	}
	due := s.Thresholds.deadline(event.SourceAt, event.Urgency)
	if err = r.ObserveCaseResponse(ctx, casecontract.ResponseObservation{
		CaseID: event.CaseID, DispatchGeneration: event.DispatchGeneration, State: "waiting_for_acceptance", DueAt: &due,
	}); err != nil {
		return err
	}
	return r.ScheduleResponseEvaluation(ctx, casecontract.ResponseEvaluationSchedule{
		EventID: eventID, DispatchGeneration: event.DispatchGeneration, DueAt: due,
	})
}

func evaluate(ctx context.Context, r Responses, event Event) error {
	candidates, err := r.Candidates(ctx, event.CaseID)
	if err != nil {
		return err
	}
	kind := "no_response"
	if !candidates {
		kind = "no_candidates"
		if err = r.ObserveCaseResponse(ctx, casecontract.ResponseObservation{
			CaseID: event.CaseID, DispatchGeneration: event.DispatchGeneration, State: kind, DueAt: event.DueAt,
		}); err != nil {
			return err
		}
	}
	return r.Signal(ctx, event.CaseID, kind, *event.DueAt)
}

func (s Outbox) Stalled(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.Work(ctx, func(ctx context.Context, r Delivery) error {
		rows, err := r.Stalled(ctx, s.Thresholds, BatchSize)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err = r.Signal(ctx, row.ID, "stalled", s.Thresholds.deadline(row.UpdatedAt, row.Urgency)); err != nil {
				return err
			}
		}
		return nil
	})
}
