package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
)

func (s OutboxDelivery) RecordCandidateDispatch(ctx context.Context, p contract.CandidateDispatch) error {
	return command.RecordCandidateDispatch(ctx, s, p)
}
