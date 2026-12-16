package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
)

func (s OutboxDelivery) RecordEmptyDispatch(ctx context.Context, p contract.EmptyDispatch) error {
	return command.RecordEmptyDispatch(ctx, s, p)
}
