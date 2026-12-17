package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
)

type CandidateDispatchStore interface {
	contract.ResponseObserver
	contract.ResponseEvaluationScheduler
}

func RecordCandidateDispatch(ctx context.Context, s CandidateDispatchStore, p contract.CandidateDispatch) error {
	window := p.StandardWindow
	if p.Urgency == "urgent" {
		window = p.UrgentWindow
	}
	due := p.SourceAt.Add(window)
	if err := s.ObserveCaseResponse(ctx, contract.ResponseObservation{
		CaseID: p.CaseID, DispatchGeneration: p.DispatchGeneration, State: "waiting_for_acceptance", DueAt: &due,
	}); err != nil {
		return err
	}
	return s.ScheduleResponseEvaluation(ctx, contract.ResponseEvaluationSchedule{
		EventID: p.EventID, DispatchGeneration: p.DispatchGeneration, DueAt: due,
	})
}
