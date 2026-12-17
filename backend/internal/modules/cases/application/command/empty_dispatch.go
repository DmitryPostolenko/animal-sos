package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
)

type EmptyDispatchStore interface {
	contract.ResponseObserver
	contract.OperatorSignalWriter
}

func RecordEmptyDispatch(ctx context.Context, s EmptyDispatchStore, p contract.EmptyDispatch) error {
	const state = "no_candidates"
	if err := s.ObserveCaseResponse(ctx, contract.ResponseObservation{
		CaseID: p.CaseID, DispatchGeneration: p.DispatchGeneration, State: state,
	}); err != nil {
		return err
	}
	return s.Signal(ctx, p.CaseID, state, p.SourceAt)
}
