package admin

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerReports(routes *gin.RouterGroup) {
	routes.GET("/reports", s.listReports)
	routes.GET("/reports/:id", s.getReport)
	routes.POST("/reports/:id/decision", s.reportCommand("decide_report"))
	routes.POST("/reports/:id/appeal/decision", s.reportCommand("decide_appeal"))
	routes.POST("/reports/:id/reply", s.reportCommand("reply_report"))
}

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

// Keep the appeal that reopened an item visible until its next final decision.
const latestAppeal = `a.report_id=r.id AND (r.current_decision_id IS NULL OR a.decision_id=r.current_decision_id)
    ORDER BY a.created_at DESC,a.id DESC LIMIT 1`

func (s *Service) listReports(c *gin.Context) {
	listDirectory(s, c, "report", readReportPage, func(r reportSummary) pgtype.UUID { return r.ID })
}

func readReportPage(ctx context.Context, tx pgx.Tx, scope directoryScope, f directoryFilters, after pgtype.UUID, limit int) ([]reportSummary, error) {
	rows, err := tx.Query(ctx, `SELECT r.id,coalesce(c.region_id,r.region_id),r.target_type,r.target_id,r.category,r.status,
        r.created_at,appeal.status FROM public.reports r LEFT JOIN public.cases c ON c.id=r.case_id
        LEFT JOIN LATERAL(SELECT a.status FROM public.report_appeals a WHERE `+latestAppeal+`) appeal ON true
        WHERE ($1 OR coalesce(c.region_id,r.region_id)=ANY($2::uuid[]))
        AND ($3::uuid IS NULL OR coalesce(c.region_id,r.region_id)=$3)
        AND ($4::text='' OR r.status=$4) AND ($5::text='' OR r.target_type=$5)
        AND ($6::text='' OR appeal.status=$6) AND ($7::uuid IS NULL OR r.id>$7) ORDER BY r.id LIMIT $8`,
		scope.global, scope.regions, f.RegionID, f.Status, f.Kind, f.State, after, limit)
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
	err := tx.QueryRow(ctx, `SELECT r.id,coalesce(c.region_id,r.region_id),r.reporter_id,r.current_decision_id,r.status,r.case_id
        FROM public.reports r LEFT JOIN public.cases c ON c.id=r.case_id
        WHERE r.id=$1 AND ($2 OR coalesce(c.region_id,r.region_id)=ANY($3::uuid[])) FOR UPDATE OF r`,
		id, scope.global, scope.regions).Scan(&r.ID, &r.Region, &r.Owner, &r.Decision, &r.Status, &caseID)
	if err == nil && caseID.Valid {
		// Lock the current region through audit/commit even when the context moved after intake.
		err = tx.QueryRow(ctx, `SELECT region_id FROM public.cases WHERE id=$1
            AND ($2 OR region_id=ANY($3::uuid[])) FOR SHARE`, caseID, scope.global, scope.regions).Scan(&r.Region)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, Action: "deny_access", TargetType: "report", TargetID: id, Reason: "Report unavailable in current staff scope"})
		if err == nil {
			err = errStaffNotFound
		}
	}
	return r, err
}

func (s *Service) getReport(c *gin.Context) {
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	var out reportDetail
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, false)
		if err != nil {
			return err
		}
		current, err := lockReport(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		out.ID, out.Owner, out.Region, out.Status = id, current.Owner, current.Region, current.Status
		err = tx.QueryRow(ctx, `SELECT target_type,target_id,category,created_at,explanation FROM public.reports WHERE id=$1`, id).
			Scan(&out.Type, &out.Target, &out.Category, &out.Created, &out.Explanation)
		if err != nil {
			return err
		}
		var appeal reportAppeal
		err = tx.QueryRow(ctx, `SELECT a.id,a.status,a.explanation,a.created_at FROM public.reports r
            JOIN public.report_appeals a ON a.report_id=r.id WHERE r.id=$1 AND `+latestAppeal, id).
			Scan(&appeal.ID, &appeal.Status, &appeal.Explanation, &appeal.Created)
		if err == nil {
			out.Appeal = &appeal
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, Action: "read_private", TargetType: "report", TargetID: id, RegionID: current.Region, Reason: "Review complaint detail"})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

type reportInput struct {
	Action string `json:"action"`
	Key    string `json:"message_key"`
	Reason string `json:"reason"`
}

func readReportInput(c *gin.Context, operation string) (reportInput, bool) {
	var body reportInput
	fields := []string{"action", "reason"}
	if operation == "reply_report" {
		fields = []string{"message_key", "reason"}
	}
	if !readDirectoryObject(c, 8192, fields, nil, nil, &body) {
		return body, false
	}
	var ok bool
	body.Reason, ok = cleanDirectoryText(body.Reason, 500)
	if !ok {
		return body, false
	}
	switch operation {
	case "decide_report":
		return body, body.Action == "uphold" || body.Action == "dismiss"
	case "decide_appeal":
		return body, body.Action == "affirm" || body.Action == "reopen_review"
	default:
		return body, slices.Contains([]string{"reports.received", "reports.review_complete", "reports.action_taken", "reports.dismissed"}, body.Key)
	}
}

func (s *Service) reportCommand(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := readUUID(c.Param("id"))
		body, ok := readReportInput(c, operation)
		if !id.Valid || !ok || c.Request.URL.RawQuery != "" {
			writeStaffError(c, errInvalidInput)
			return
		}
		request, err := s.newDirectoryRequest(c, operation, id, body)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		ctx := c.Request.Context()
		var result any
		err = s.tx(ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='1500ms'"); err != nil {
				return err
			}
			actor, err := s.fullStaff(c, tx, true)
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
		if err != nil {
			var dbErr *pgconn.PgError
			if errors.As(err, &dbErr) && dbErr.Code == "55P03" {
				err = &staffProblem{status: http.StatusConflict, code: "REQUEST_IN_PROGRESS", retryAfter: 2}
			}
			writeStaffError(c, err)
			return
		}
		status := http.StatusOK
		if operation == "reply_report" {
			status = http.StatusAccepted
		}
		c.JSON(status, result)
	}
}

func decideReport(ctx context.Context, tx pgx.Tx, r scopedReport, actor pgtype.UUID, body reportInput, replay pgtype.UUID) (reportDecision, error) {
	var out reportDecision
	id := replay
	if !id.Valid {
		if r.Status != "pending_review" {
			return out, staffTransitionDenied
		}
		err := tx.QueryRow(ctx, `INSERT INTO public.report_decisions(report_id,action,actor_id,reason)
            VALUES($1,$2,$3,$4) RETURNING id`, r.ID, body.Action, actor, body.Reason).Scan(&id)
		if err != nil {
			return out, err
		}
		_, err = tx.Exec(ctx, `UPDATE public.reports SET status=CASE WHEN $2::text='uphold' THEN 'resolved' ELSE 'dismissed' END,
            current_decision_id=$3 WHERE id=$1`, r.ID, body.Action, id)
		if err != nil {
			return out, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO public.moderation_notices(recipient_id,report_id,message_key)
            VALUES($1,$2,'reports.review_complete')`, r.Owner, r.ID)
		if err != nil {
			return out, err
		}
	}
	err := tx.QueryRow(ctx, `SELECT id,report_id,CASE WHEN action='uphold' THEN 'resolved' ELSE 'dismissed' END,
        action,actor_id,decided_at FROM public.report_decisions WHERE id=$1 AND report_id=$2`, id, r.ID).
		Scan(&out.ID, &out.Report, &out.Status, &out.Action, &out.Actor, &out.Decided)
	return out, err
}

func decideAppeal(ctx context.Context, tx pgx.Tx, r scopedReport, actor pgtype.UUID, body reportInput, replay pgtype.UUID) (appealReceipt, error) {
	var out appealReceipt
	if replay.Valid {
		err := tx.QueryRow(ctx, "SELECT id,status FROM public.report_appeals WHERE id=$1 AND report_id=$2", replay, r.ID).Scan(&out.ID, &out.Status)
		return out, err
	}
	err := tx.QueryRow(ctx, `UPDATE public.report_appeals SET action=$3,actor_id=$4,reason=$5,decided_at=clock_timestamp(),
        status=CASE WHEN $3='affirm' THEN 'dismissed' ELSE 'resolved' END
        WHERE report_id=$1 AND decision_id=$2 AND status='pending_review' RETURNING id,status`, r.ID, r.Decision, body.Action, actor, body.Reason).Scan(&out.ID, &out.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, staffTransitionDenied
	}
	if err == nil && body.Action == "reopen_review" {
		_, err = tx.Exec(ctx, "UPDATE public.reports SET status='pending_review',current_decision_id=NULL WHERE id=$1", r.ID)
	}
	return out, err
}

func queueReportReply(ctx context.Context, tx pgx.Tx, r scopedReport, key string, replay pgtype.UUID) (reportReply, error) {
	var out reportReply
	if replay.Valid {
		err := tx.QueryRow(ctx, `SELECT id,'queued',created_at FROM public.moderation_notices
            WHERE id=$1 AND recipient_id=$2 AND report_id=$3`, replay, r.Owner, r.ID).Scan(&out.ID, &out.State, &out.Created)
		return out, err
	}
	if !validReplyForStatus(r.Status, key) {
		return out, staffTransitionDenied
	}
	err := tx.QueryRow(ctx, `INSERT INTO public.moderation_notices(recipient_id,report_id,message_key) VALUES($1,$2,$3)
        RETURNING id,'queued',created_at`, r.Owner, r.ID, key).Scan(&out.ID, &out.State, &out.Created)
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
