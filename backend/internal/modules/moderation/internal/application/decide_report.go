package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// DecisionStore participates in the caller's transaction. Only the caller
// commits, together with the staff receipt and audit.
type DecisionStore interface {
	InsertDecision(ctx context.Context, report value.ID, action string, actor value.ID, reason string) (value.ID, error)
	SetDecision(ctx context.Context, report value.ID, action string, decision value.ID) error
	QueueDecisionNotice(ctx context.Context, recipient value.ID, report value.ID) error
	ReadDecision(ctx context.Context, decision value.ID, report value.ID) (contract.ReportDecision, error)
}

func DecideReport(ctx context.Context, store DecisionStore, p contract.DecideReportParams) (contract.ReportDecision, error) {
	if !domain.AllowsReportDecision(p.Status, p.Action) {
		return contract.ReportDecision{}, contract.ErrDecisionNotAllowed
	}
	id, err := store.InsertDecision(ctx, p.Report, p.Action, p.Actor, p.Reason)
	if err != nil {
		return contract.ReportDecision{}, err
	}
	if err := store.SetDecision(ctx, p.Report, p.Action, id); err != nil {
		return contract.ReportDecision{}, err
	}
	if err := store.QueueDecisionNotice(ctx, p.Reporter, p.Report); err != nil {
		return contract.ReportDecision{}, err
	}
	return store.ReadDecision(ctx, id, p.Report)
}
