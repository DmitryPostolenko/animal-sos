package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s OutboxDelivery) EvaluateCaseResponseDeadline(ctx context.Context, p contract.ResponseDeadline) (bool, error) {
	return command.EvaluateResponseDeadline(ctx, s, p)
}

func (s OutboxDelivery) ReadResponseCandidates(ctx context.Context, id value.ID) (bool, bool, error) {
	available, err := s.q.HasResponseCandidates(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	return available, err == nil, err
}
