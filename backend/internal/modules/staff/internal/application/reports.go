package application

import (
	"context"
	"errors"
	"slices"
	"time"

	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func setReportFilter(f *directoryFilters, name, value string) bool {
	if name == "target_type" {
		f.Kind = value
		return slices.Contains([]string{"case", "media", "message", "user"}, value)
	}
	if !slices.Contains([]string{"pending_review", "resolved", "dismissed"}, value) {
		return false
	}
	if name == "status" {
		f.Status = value
	} else {
		f.State = value
	}
	return true
}

type reportAppeal struct {
	ID          value.ID  `json:"id"`
	Status      string    `json:"status"`
	Explanation string    `json:"explanation"`
	Created     time.Time `json:"created_at"`
}

type reportDetail struct {
	moderation.ReportFields
	Owner       value.ID      `json:"reporter_id"`
	Explanation *string       `json:"explanation"`
	Appeal      *reportAppeal `json:"appeal"`
}

type reportDecision struct {
	ID      value.ID  `json:"id"`
	Report  value.ID  `json:"report_id"`
	Status  string    `json:"status"`
	Action  string    `json:"action"`
	Actor   value.ID  `json:"actor_id"`
	Decided time.Time `json:"decided_at"`
}

type appealReceipt struct {
	ID     value.ID `json:"id"`
	Status string   `json:"status"`
}

type reportReply struct {
	ID      value.ID  `json:"id"`
	State   string    `json:"state"`
	Created time.Time `json:"created_at"`
}

func readReportPage(ctx context.Context, tx ReviewsStore, scope directoryScope, f directoryFilters, after value.ID, limit int) ([]moderation.ReportSummary, error) {
	return tx.Reports().ReportPage(ctx, moderation.StaffReportPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    f.RegionID,
		Status:      f.Status,
		Kind:        f.Kind,
		State:       f.State,
		After:       after,
		Limit:       limit,
	})
}

type scopedReport struct {
	ID, Region, Owner, Decision value.ID
	Status                      string
}

func lockReport(ctx context.Context, tx ReviewsStore, actor Principal, id value.ID) (scopedReport, error) {
	var r scopedReport
	var caseID value.ID
	scope := scopeDirectory(actor.Roles)
	reportCaseRow, err := tx.Reports().ReportCase(ctx, id, scope.global, scope.regions)
	r.ID = reportCaseRow.ID
	r.Region = reportCaseRow.Region
	r.Owner = reportCaseRow.Owner
	r.Decision = reportCaseRow.Decision
	r.Status = reportCaseRow.Status
	caseID = reportCaseRow.CaseID
	if err == nil && caseID.Valid {
		// Lock the current region through audit/commit even when the context moved after intake.
		r.Region, err = tx.Reports().LockReportCase(ctx, caseID, scope.global, scope.regions)
	}
	if errors.Is(err, value.ErrMissing) {
		err = insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, Action: "deny_access", TargetType: "report", TargetID: id, Reason: "Report unavailable in current staff scope"})
		if err == nil {
			err = ErrStaffNotFound
		}
	}
	return r, err
}

type ReportInput struct {
	Action string `json:"action"`
	Key    string `json:"message_key"`
	Reason string `json:"reason"`
}

func decideReport(ctx context.Context, tx ReviewsStore, r scopedReport, actor value.ID, body ReportInput, replay value.ID) (reportDecision, error) {
	var out reportDecision
	id := replay
	if !id.Valid {
		if r.Status != "pending_review" {
			return out, staffTransitionDenied
		}
		insertDecisionValue, err := tx.Reports().InsertDecision(ctx, r.ID, body.Action, actor, body.Reason)
		id = insertDecisionValue
		if err != nil {
			return out, err
		}
		err = tx.Reports().DecideReport(ctx, r.ID, body.Action, id)
		if err != nil {
			return out, err
		}
		err = tx.Reports().SendDecision(ctx, r.Owner, r.ID)
		if err != nil {
			return out, err
		}
	}
	readDecisionRow, err := tx.Reports().ReadDecision(ctx, id, r.ID)
	out.ID = readDecisionRow.ID
	out.Report = readDecisionRow.Report
	out.Status = readDecisionRow.Status
	out.Action = readDecisionRow.Action
	out.Actor = readDecisionRow.Actor
	out.Decided = readDecisionRow.Decided
	return out, err
}

func decideAppeal(ctx context.Context, tx ReviewsStore, r scopedReport, actor value.ID, body ReportInput, replay value.ID) (appealReceipt, error) {
	var out appealReceipt
	if replay.Valid {
		lockAppealRow, err := tx.Reports().LockAppeal(ctx, replay, r.ID)
		out.ID = lockAppealRow.ID
		out.Status = lockAppealRow.Status
		return out, err
	}
	decideAppealRow, err := tx.Reports().DecideAppeal(ctx, moderation.StaffDecideAppealParams{
		ID:       r.ID,
		Decision: r.Decision,
		Action:   body.Action,
		Actor:    actor,
		Reason:   body.Reason,
	})
	out.ID = decideAppealRow.ID
	out.Status = decideAppealRow.Status
	if errors.Is(err, value.ErrMissing) {
		return out, staffTransitionDenied
	}
	if err == nil && body.Action == "reopen_review" {
		err = tx.Reports().ApplyAppeal(ctx, r.ID)
	}
	return out, err
}

func queueReportReply(ctx context.Context, tx ReviewsStore, r scopedReport, key string, replay value.ID) (reportReply, error) {
	var out reportReply
	if replay.Valid {
		findReportReplyRow, err := tx.Reports().FindReportReply(ctx, replay, r.Owner, r.ID)
		out.ID = findReportReplyRow.ID
		out.State = findReportReplyRow.State
		out.Created = findReportReplyRow.Created
		return out, err
	}
	if !moderation.ValidReply(r.Status, key) {
		return out, staffTransitionDenied
	}
	insertReportReplyRow, err := tx.Reports().InsertReportReply(ctx, r.Owner, r.ID, key)
	out.ID = insertReportReplyRow.ID
	out.State = insertReportReplyRow.State
	out.Created = insertReportReplyRow.Created
	return out, err
}

func (s Reviews) ReportDetail(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
) (reportDetail, error) {
	var out reportDetail
	err := s.Work(ctx, func(ctx context.Context, tx ReviewsStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		current, err := lockReport(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		out.ID, out.Owner, out.Region, out.Status = id, current.Owner, current.Region, current.Status
		reportDetailRow, err := tx.Reports().ReportDetail(ctx, id)
		out.Type = reportDetailRow.Type
		out.Target = reportDetailRow.Target
		out.Category = reportDetailRow.Category
		out.Created = reportDetailRow.Created
		out.Explanation = reportDetailRow.Explanation
		if err != nil {
			return err
		}
		var appeal reportAppeal
		latestAppealRow, err := tx.Reports().LatestAppeal(ctx, id)
		appeal.ID = latestAppealRow.ID
		appeal.Status = latestAppealRow.Status
		appeal.Explanation = latestAppealRow.Explanation
		appeal.Created = latestAppealRow.Created
		if err == nil {
			out.Appeal = &appeal
		} else if !errors.Is(err, value.ErrMissing) {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, Action: "read_private", TargetType: "report", TargetID: id, RegionID: current.Region, Reason: "Review complaint detail"})
	})
	return out, err
}

func (s Reviews) ApplyReportAction(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	operation string,
	request Request,
	body ReportInput,
) (any, error) {
	var result any
	err := s.Work(ctx, func(ctx context.Context, tx ReviewsStore) error {
		if err := tx.LimitWait(ctx); err != nil {
			return err
		}
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		current, err := lockReport(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if operation != "reply_report" {
			if err = requireDirectoryStepUp(ctx, tx, actor, "report"); err != nil {
				return err
			}
		}
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil {
			return err
		}
		var resultID value.ID
		action := "moderate"
		switch operation {
		case "decide_report":
			var d reportDecision
			d, err = decideReport(ctx, tx, current, actor.AccountID, body, replay)
			result, resultID = d, d.ID
		case "decide_appeal":
			var a appealReceipt
			a, err = decideAppeal(ctx, tx, current, actor.AccountID, body, replay)
			result, resultID = a, a.ID
		case "reply_report":
			var n reportReply
			n, err = queueReportReply(ctx, tx, current, body.Key, replay)
			result, resultID, action = n, n.ID, "send_reply"
		}
		if err != nil || replay.Valid {
			return err
		}
		return request.record(ctx, tx, resultID, auditEntry{ActorID: actor.AccountID, RegionID: current.Region,
			TargetType: "report", TargetID: id, Reason: body.Reason, Action: action})
	})
	if errors.Is(err, ErrBusy) {
		err = &Failure{Code: "REQUEST_IN_PROGRESS", RetryAfter: 2}
	}
	return result, err
}

func (s Reviews) ListReports(ctx context.Context, c Credentials, query string) (directoryPage[moderation.ReportSummary], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "report")
	if err != nil {
		return directoryPage[moderation.ReportSummary]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "report", cursor, readReportPage, limit, func(v moderation.ReportSummary) value.ID { return v.ID })
}
