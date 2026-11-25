package admin

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerOperations(routes *gin.RouterGroup) {
	routes.GET("/operator-tasks", s.listOperatorTasks)
	routes.POST("/operator-tasks/:id/resolve", s.changeQueueItem("operator_task"))
	routes.GET("/jobs", s.listJobs)
	routes.POST("/jobs/:id/requeue", s.changeQueueItem("job"))
	routes.GET("/operations", s.operations)
}

func validQueueFilter(target, field, value string) bool {
	switch target {
	case "operator_task":
		if field == "kind" {
			return slices.Contains([]string{"no_candidates", "no_response", "stalled", "assignment_handoff", "account_deletion_review", "case_reopen_review", "moderation_appeal"}, value)
		}
		return value == "open" || value == "resolved"
	case "job":
		if field == "kind" {
			return slices.Contains([]string{"dispatch", "notification_delivery", "case_escalation", "media_processing", "deletion", "retention"}, value)
		}
		return slices.Contains([]string{"ready", "running", "retrying", "failed", "succeeded", "cancelled"}, value)
	default:
		return false
	}
}

type operatorTask struct {
	ID        pgtype.UUID        `json:"id"`
	RegionID  pgtype.UUID        `json:"region_id"`
	Kind      string             `json:"kind"`
	CaseID    pgtype.UUID        `json:"case_id"`
	CreatedAt pgtype.Timestamptz `json:"created_at"`
	DueAt     pgtype.Timestamptz `json:"due_at"`
	State     string             `json:"state"`
}

const taskColumns = `id, region_id, kind, case_id, created_at, due_at,
	CASE WHEN resolved_at IS NULL THEN 'open' ELSE 'resolved' END`

func (s *Service) listOperatorTasks(c *gin.Context) {
	listDirectory(s, c, "operator_task", readTaskPage, func(t operatorTask) pgtype.UUID { return t.ID })
}

func readTaskPage(ctx context.Context, tx pgx.Tx, scope directoryScope, f directoryFilters, after pgtype.UUID, limit int) ([]operatorTask, error) {
	rows, err := tx.Query(ctx, `SELECT `+taskColumns+` FROM public.operator_tasks
		WHERE ($1::boolean OR region_id = ANY($2::uuid[])) AND ($3::uuid IS NULL OR region_id = $3)
		  AND ($4::text = '' OR kind = $4)
		  AND ($5::text = '' OR (resolved_at IS NULL) = ($5 = 'open'))
		  AND ($6::uuid IS NULL OR id > $6) ORDER BY id LIMIT $7`,
		scope.global, scope.regions, f.RegionID, f.Kind, f.State, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]operatorTask{}, rows, pgx.RowToStructByPos[operatorTask])
}

type operationsSummary struct {
	FailedJobs               int64              `json:"failed_jobs"`
	UndeliveredNotifications int64              `json:"undelivered_notifications"`
	OldestPendingJobDueAt    pgtype.Timestamptz `json:"oldest_pending_job_due_at"`
}

func (s *Service) operations(c *gin.Context) {
	f, _, _, err := parseDirectoryQuery(c.Request.URL.RawQuery, "operations")
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	var summary operationsSummary
	err = s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, false)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		if f.RegionID.Valid && !scope.allows(f.RegionID) {
			return denyDirectory(ctx, tx, actor, "job", "Operations region outside staff scope", errAccessDenied)
		}
		err = tx.QueryRow(ctx, staffJobs+`
			SELECT count(*) FILTER (WHERE state = 'failed'),
			       count(*) FILTER (WHERE kind = 'notification_delivery' AND state IN ('ready','running','retrying','failed')),
			       min(due_at) FILTER (WHERE state IN ('ready','retrying'))
			FROM jobs WHERE ($1::boolean OR region_id = ANY($2::uuid[]))
			 AND ($3::uuid IS NULL OR region_id = $3)`,
			scope.global, scope.regions, f.RegionID).Scan(&summary.FailedJobs, &summary.UndeliveredNotifications, &summary.OldestPendingJobDueAt)
		if err != nil {
			return err
		}
		region := f.RegionID
		if !region.Valid && !scope.global && len(scope.regions) == 1 {
			region = scope.regions[0]
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, Action: "read_private", TargetType: "job", RegionID: region, Reason: "Staff operations summary read"})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (s *Service) changeQueueItem(target string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := readUUID(c.Param("id"))
		var body struct {
			Reason string `json:"reason"`
		}
		if !id.Valid || c.Request.URL.RawQuery != "" || !readDirectoryObject(c, 4096, []string{"reason"}, nil, nil, &body) {
			writeStaffError(c, errInvalidInput)
			return
		}
		reason, valid := cleanDirectoryText(body.Reason, 500)
		if !valid {
			writeStaffError(c, errInvalidInput)
			return
		}
		operation := "resolve_task"
		if target == "job" {
			operation = "requeue_job"
		}
		request, err := s.newDirectoryRequest(c, operation, id, reason)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		ctx := c.Request.Context()
		var result any
		err = s.tx(ctx, func(tx pgx.Tx) error {
			actor, err := s.fullStaff(c, tx, true)
			if err != nil {
				return err
			}
			event := auditEntry{ActorID: actor.AccountID, TargetID: id, TargetType: target, Reason: reason}
			scope := scopeDirectory(actor.Roles)
			if target == "job" {
				if err := requireDirectoryStepUp(ctx, tx, actor, target); err != nil {
					return err
				}
				event.Action = "requeue"
				result, err = requeueJob(ctx, tx, scope, request, event)
			} else {
				event.Action = "resolve_task"
				result, err = resolveTask(ctx, tx, scope, request, event)
			}
			if errors.Is(err, pgx.ErrNoRows) {
				return denyDirectory(ctx, tx, actor, target, "Queue item unavailable in current staff scope", errStaffNotFound)
			}
			return err
		})
		if err != nil {
			writeStaffError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func resolveTask(ctx context.Context, tx pgx.Tx, scope directoryScope, request directoryRequest, event auditEntry) (operatorTask, error) {
	var t operatorTask
	err := tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM public.operator_tasks
		WHERE id=$1 AND ($2::boolean OR region_id=ANY($3::uuid[])) FOR UPDATE`,
		event.TargetID, scope.global, scope.regions).Scan(&t.ID, &t.RegionID, &t.Kind, &t.CaseID, &t.CreatedAt, &t.DueAt, &t.State)
	if err != nil {
		return t, err
	}
	replay, err := request.replay(ctx, tx, event.ActorID)
	if err != nil || replay.Valid {
		return t, err
	}
	if t.State != "open" {
		return t, staffTransitionDenied
	}
	if _, err := tx.Exec(ctx, "UPDATE public.operator_tasks SET resolved_at=clock_timestamp() WHERE id=$1", t.ID); err != nil {
		return t, err
	}
	t.State = "resolved"
	event.RegionID = t.RegionID
	return t, request.record(ctx, tx, t.ID, event)
}
