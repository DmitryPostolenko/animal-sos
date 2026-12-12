package admin

import (
	"context"
	"errors"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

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

func readTaskPage(ctx context.Context, tx pgx.Tx, scope directoryScope, f directoryFilters, after pgtype.UUID, limit int) ([]operatorTask, error) {
	rows, err := postgres.TaskPage(ctx, tx, postgres.TaskPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    f.RegionID,
		Kind:        f.Kind,
		State:       f.State,
		After:       after,
		Limit:       limit,
	})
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

func resolveTask(ctx context.Context, tx pgx.Tx, scope directoryScope, request directoryRequest, event auditEntry) (operatorTask, error) {
	var t operatorTask
	err := postgres.LockTask(ctx, tx, event.TargetID, scope.global, scope.regions).Scan(&t.ID, &t.RegionID, &t.Kind, &t.CaseID, &t.CreatedAt, &t.DueAt, &t.State)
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
	if _, err := postgres.ResolveTask(ctx, tx, t.ID); err != nil {
		return t, err
	}
	t.State = "resolved"
	event.RegionID = t.RegionID
	return t, request.record(ctx, tx, t.ID, event)
}

func (s *Service) operationsSummary(
	ctx context.Context,
	credentials staffCredentials,
	f directoryFilters,
) (operationsSummary, error) {
	var summary operationsSummary
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		if f.RegionID.Valid && !scope.allows(f.RegionID) {
			return denyDirectory(ctx, tx, actor, "job", "Operations region outside staff scope", errAccessDenied)
		}
		err = postgres.Operations(ctx, tx, scope.global, scope.regions, f.RegionID).Scan(&summary.FailedJobs, &summary.UndeliveredNotifications, &summary.OldestPendingJobDueAt)
		if err != nil {
			return err
		}
		region := f.RegionID
		if !region.Valid && !scope.global && len(scope.regions) == 1 {
			region = scope.regions[0]
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, Action: "read_private", TargetType: "job", RegionID: region, Reason: "Staff operations summary read"})
	})
	return summary, err
}

func (s *Service) updateQueue(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	target string,
	reason string,
	request directoryRequest,
) (any, error) {
	var result any
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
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
	return result, err
}
