package application

import (
	"context"
	"errors"

	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func readReportedMessage(ctx context.Context, tx ReviewsStore, report scopedReport) (messaging.ReportedMessage, error) {
	if !report.CaseID.Valid {
		return messaging.ReportedMessage{}, value.ErrMissing
	}
	reports := tx.Reports()
	if report.Status != "pending_review" {
		if !report.Decision.Valid {
			return messaging.ReportedMessage{}, value.ErrMissing
		}
		// With a final decision, LatestAppeal is scoped to that decision.
		appeal, err := reports.LatestAppeal(ctx, report.ID)
		if err != nil {
			return messaging.ReportedMessage{}, err
		}
		if appeal.Status != "pending_review" {
			return messaging.ReportedMessage{}, value.ErrMissing
		}
	}
	target, err := reports.ReportDetail(ctx, report.ID)
	if err != nil {
		return messaging.ReportedMessage{}, err
	}
	if target.Type != "message" || !target.Target.Valid {
		return messaging.ReportedMessage{}, value.ErrMissing
	}
	message, err := tx.ReportMessage()(ctx, report.CaseID, target.Target)
	if err == nil && message.ID != target.Target {
		return messaging.ReportedMessage{}, value.ErrMissing
	}
	return message, err
}

func (s Reviews) ReportMessage(ctx context.Context, credentials Credentials, id value.ID, reason string) (messaging.ReportedMessage, error) {
	reason, valid := CleanDirectoryText(reason, 500)
	if !id.Valid || !valid {
		return messaging.ReportedMessage{}, ErrInvalidInput
	}
	var result messaging.ReportedMessage
	err := s.Work(ctx, func(ctx context.Context, tx ReviewsStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		report, err := lockReport(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		result, err = readReportedMessage(ctx, tx, report)
		if errors.Is(err, value.ErrMissing) {
			if err := insertAudit(ctx, tx, auditEntry{
				ActorID: actor.AccountID, TargetID: id, RegionID: report.Region,
				Action: "deny_access", TargetType: "report", Reason: "Reported message unavailable",
			}); err != nil {
				return err
			}
			return ErrStaffNotFound
		}
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: actor.AccountID, TargetID: result.ID, RegionID: report.Region,
			Action: "read_private", TargetType: "message", Reason: reason,
		})
	})
	if err != nil {
		return messaging.ReportedMessage{}, err
	}
	return result, nil
}
