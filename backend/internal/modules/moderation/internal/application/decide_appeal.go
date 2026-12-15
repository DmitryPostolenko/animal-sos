package application

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// AppealDecisionStore participates in the caller's report-locked transaction.
type AppealDecisionStore interface {
	// ResolvePendingAppeal returns value.ErrMissing when no pending appeal
	// matches the report and its current decision.
	ResolvePendingAppeal(ctx context.Context, p contract.DecideAppealParams) (contract.AppealDecision, error)
	ReopenReport(ctx context.Context, report value.ID) error
}

func DecideAppeal(ctx context.Context, store AppealDecisionStore, p contract.DecideAppealParams) (contract.AppealDecision, error) {
	action := domain.AppealAction(p.Action)
	if !action.Valid() {
		return contract.AppealDecision{}, contract.ErrDecisionNotAllowed
	}
	resolved, err := store.ResolvePendingAppeal(ctx, p)
	if errors.Is(err, value.ErrMissing) {
		return contract.AppealDecision{}, contract.ErrDecisionNotAllowed
	}
	if err != nil {
		return contract.AppealDecision{}, err
	}
	if action == domain.ReopenReview {
		if err := store.ReopenReport(ctx, p.Report); err != nil {
			return contract.AppealDecision{}, err
		}
	}
	return resolved, nil
}
