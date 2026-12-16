package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
)

func (s OutboxDelivery) RecordCandidateDispatch(ctx context.Context, p contract.CandidateDispatch) error {
	return command.RecordCandidateDispatch(ctx, s, p)
}
