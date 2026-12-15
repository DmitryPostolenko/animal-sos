package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ReportReplyWriter inserts the notice in the caller's transaction.
type ReportReplyWriter interface {
	InsertReportReply(ctx context.Context, reporter value.ID, report value.ID, messageKey string) (contract.ReportReply, error)
}

func QueueReportReply(ctx context.Context, writer ReportReplyWriter, p contract.QueueReportReplyParams) (contract.ReportReply, error) {
	if !domain.AllowsReportReply(p.Status, p.MessageKey) {
		return contract.ReportReply{}, contract.ErrReplyNotAllowed
	}
	return writer.InsertReportReply(ctx, p.Reporter, p.Report, p.MessageKey)
}
