package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ResponseDeadlineStore is the set of operations needed after the job is fenced.
type ResponseDeadlineStore interface {
	contract.ResponseObserver
	contract.OperatorSignalWriter
	ReadResponseCandidates(context.Context, value.ID) (available, found bool, err error)
}

func EvaluateResponseDeadline(ctx context.Context, s ResponseDeadlineStore, p contract.ResponseDeadline) (bool, error) {
	candidates, found, err := s.ReadResponseCandidates(ctx, p.CaseID)
	if err != nil || !found {
		return false, err
	}
	kind := "no_response"
	if !candidates {
		kind = "no_candidates"
		if err = s.ObserveCaseResponse(ctx, contract.ResponseObservation{
			CaseID: p.CaseID, DispatchGeneration: p.DispatchGeneration, State: kind, DueAt: &p.DueAt,
		}); err != nil {
			return false, err
		}
	}
	if err = s.Signal(ctx, p.CaseID, kind, p.DueAt); err != nil {
		return false, err
	}
	return true, nil
}
