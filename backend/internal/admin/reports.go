package admin

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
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

type reportFields struct {
	ID       pgtype.UUID `json:"id"`
	Region   pgtype.UUID `json:"region_id"`
	Type     string      `json:"target_type"`
	Target   pgtype.UUID `json:"target_id"`
	Category string      `json:"category"`
	Status   string      `json:"status"`
	Created  time.Time   `json:"created_at"`
}

type reportSummary struct {
	reportFields
	Appeal *string `json:"appeal_status"`
}

type reportAppeal struct {
	ID          pgtype.UUID `json:"id"`
	Status      string      `json:"status"`
	Explanation string      `json:"explanation"`
	Created     time.Time   `json:"created_at"`
}

type reportDetail struct {
	reportFields
	Owner       pgtype.UUID   `json:"reporter_id"`
	Explanation *string       `json:"explanation"`
	Appeal      *reportAppeal `json:"appeal"`
}

type reportDecision struct {
	ID      pgtype.UUID `json:"id"`
	Report  pgtype.UUID `json:"report_id"`
	Status  string      `json:"status"`
	Action  string      `json:"action"`
	Actor   pgtype.UUID `json:"actor_id"`
	Decided time.Time   `json:"decided_at"`
}

type appealReceipt struct {
	ID     pgtype.UUID `json:"id"`
	Status string      `json:"status"`
}

type reportReply struct {
	ID      pgtype.UUID `json:"id"`
	State   string      `json:"state"`
	Created time.Time   `json:"created_at"`
}

func readReportPage(ctx context.Context, tx pgx.Tx, scope directoryScope, f directoryFilters, after pgtype.UUID, limit int) ([]reportSummary, error) {
	rows, err := postgres.ReportPage(ctx, tx, postgres.ReportPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    f.RegionID,
		Status:      f.Status,
		Kind:        f.Kind,
		State:       f.State,
		After:       after,
		Limit:       limit,
	})
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]reportSummary{}, rows, func(row pgx.CollectableRow) (reportSummary, error) {
		var r reportSummary
		err := row.Scan(&r.ID, &r.Region, &r.Type, &r.Target, &r.Category, &r.Status, &r.Created, &r.Appeal)
		return r, err
	})
}

type scopedReport struct {
	ID, Region, Owner, Decision pgtype.UUID
	Status                      string
}

func lockReport(ctx context.Context, tx pgx.Tx, actor staffPrincipal, id pgtype.UUID) (scopedReport, error) {
	var r scopedReport
	var caseID pgtype.UUID
	scope := scopeDirectory(actor.Roles)
	err := postgres.ReportCase(ctx, tx, id, scope.global, scope.regions).Scan(&r.ID, &r.Region, &r.Owner, &r.Decision, &r.Status, &caseID)
	if err == nil && caseID.Valid {
		// Lock the current region through audit/commit even when the context moved after intake.
		err = postgres.LockReportCase(ctx, tx, caseID, scope.global, scope.regions).Scan(&r.Region)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, Action: "deny_access", TargetType: "report", TargetID: id, Reason: "Report unavailable in current staff scope"})
		if err == nil {
			err = errStaffNotFound
		}
	}
	return r, err
}

type reportInput struct {
	Action string `json:"action"`
	Key    string `json:"message_key"`
	Reason string `json:"reason"`
}

func decideReport(ctx context.Context, tx pgx.Tx, r scopedReport, actor pgtype.UUID, body reportInput, replay pgtype.UUID) (reportDecision, error) {
	var out reportDecision
	id := replay
	if !id.Valid {
		if r.Status != "pending_review" {
			return out, staffTransitionDenied
		}
		err := postgres.InsertDecision(ctx, tx, r.ID, body.Action, actor, body.Reason).Scan(&id)
		if err != nil {
			return out, err
		}
		_, err = postgres.DecideReport(ctx, tx, r.ID, body.Action, id)
		if err != nil {
			return out, err
		}
		_, err = postgres.SendDecision(ctx, tx, r.Owner, r.ID)
		if err != nil {
			return out, err
		}
	}
	err := postgres.ReadDecision(ctx, tx, id, r.ID).
		Scan(&out.ID, &out.Report, &out.Status, &out.Action, &out.Actor, &out.Decided)
	return out, err
}

func decideAppeal(ctx context.Context, tx pgx.Tx, r scopedReport, actor pgtype.UUID, body reportInput, replay pgtype.UUID) (appealReceipt, error) {
	var out appealReceipt
	if replay.Valid {
		err := postgres.LockAppeal(ctx, tx, replay, r.ID).Scan(&out.ID, &out.Status)
		return out, err
	}
	err := postgres.DecideAppeal(ctx, tx, postgres.DecideAppealParams{
		ID:       r.ID,
		Decision: r.Decision,
		Action:   body.Action,
		Actor:    actor,
		Reason:   body.Reason,
	}).Scan(&out.ID, &out.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, staffTransitionDenied
	}
	if err == nil && body.Action == "reopen_review" {
		_, err = postgres.ApplyAppeal(ctx, tx, r.ID)
	}
	return out, err
}

func queueReportReply(ctx context.Context, tx pgx.Tx, r scopedReport, key string, replay pgtype.UUID) (reportReply, error) {
	var out reportReply
	if replay.Valid {
		err := postgres.FindReportReply(ctx, tx, replay, r.Owner, r.ID).Scan(&out.ID, &out.State, &out.Created)
		return out, err
	}
	if !validReplyForStatus(r.Status, key) {
		return out, staffTransitionDenied
	}
	err := postgres.InsertReportReply(ctx, tx, r.Owner, r.ID, key).Scan(&out.ID, &out.State, &out.Created)
	return out, err
}

func validReplyForStatus(status, key string) bool {
	switch status {
	case "pending_review":
		return key == "reports.received"
	case "resolved":
		return key == "reports.review_complete" || key == "reports.action_taken"
	case "dismissed":
		return key == "reports.review_complete" || key == "reports.dismissed"
	}
	return false
}

func (s *Service) reportDetail(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
) (reportDetail, error) {
	var out reportDetail
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		current, err := lockReport(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		out.ID, out.Owner, out.Region, out.Status = id, current.Owner, current.Region, current.Status
		err = postgres.ReportDetail(ctx, tx, id).
			Scan(&out.Type, &out.Target, &out.Category, &out.Created, &out.Explanation)
		if err != nil {
			return err
		}
		var appeal reportAppeal
		err = postgres.LatestAppeal(ctx, tx, id).
			Scan(&appeal.ID, &appeal.Status, &appeal.Explanation, &appeal.Created)
		if err == nil {
			out.Appeal = &appeal
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, Action: "read_private", TargetType: "report", TargetID: id, RegionID: current.Region, Reason: "Review complaint detail"})
	})
	return out, err
}

func (s *Service) applyReportAction(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	operation string,
	request directoryRequest,
	body reportInput,
) (any, error) {
	var result any
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := dbtx.SetLockTimeout(ctx, tx); err != nil {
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
		var resultID pgtype.UUID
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
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "55P03" {
		err = &staffProblem{status: http.StatusConflict, code: "REQUEST_IN_PROGRESS", retryAfter: 2}
	}
	return result, err
}
