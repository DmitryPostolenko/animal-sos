package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
)

func (s OutboxDelivery) RecordEmptyDispatch(ctx context.Context, p contract.EmptyDispatch) error {
	return command.RecordEmptyDispatch(ctx, s, p)
}
