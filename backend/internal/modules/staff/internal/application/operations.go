package application

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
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

func readTaskPage(ctx context.Context, tx OperationsStore, scope directoryScope, f directoryFilters, after value.ID, limit int) ([]OperatorTask, error) {
	return tx.TaskPage(ctx, TaskPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    f.RegionID,
		Kind:        f.Kind,
		State:       f.State,
		After:       after,
		Limit:       limit,
	})
}

type operationsSummary struct {
	FailedJobs               int64      `json:"failed_jobs"`
	UndeliveredNotifications int64      `json:"undelivered_notifications"`
	OldestPendingJobDueAt    *time.Time `json:"oldest_pending_job_due_at"`
}

func resolveTask(ctx context.Context, tx OperationsStore, scope directoryScope, request Request, event auditEntry) (OperatorTask, error) {
	t, err := tx.LockTask(ctx, event.TargetID, scope.global, scope.regions)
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
	if err := tx.ResolveTask(ctx, t.ID); err != nil {
		return t, err
	}
	t.State = "resolved"
	event.RegionID = t.RegionID
	return t, request.record(ctx, tx, t.ID, event)
}

func (s Operations) OperationsSummary(
	ctx context.Context,
	credentials Credentials,
	f directoryFilters,
) (operationsSummary, error) {
	var summary operationsSummary
	err := s.Work(ctx, func(ctx context.Context, tx OperationsStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		if f.RegionID.Valid && !scope.allows(f.RegionID) {
			return denyDirectory(ctx, tx, actor, "job", "Operations region outside staff scope", errAccessDenied)
		}
		operationsRow, err := tx.Jobs().Operations(ctx, scope.global, scope.regions, f.RegionID)
		summary.FailedJobs = operationsRow.FailedJobs
		summary.UndeliveredNotifications = operationsRow.UndeliveredNotifications
		summary.OldestPendingJobDueAt = operationsRow.OldestPendingJobDueAt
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

func (s Operations) UpdateQueue(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	target string,
	reason string,
	request Request,
) (any, error) {
	var result any
	err := s.Work(ctx, func(ctx context.Context, tx OperationsStore) error {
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
		if errors.Is(err, value.ErrMissing) {
			return denyDirectory(ctx, tx, actor, target, "Queue item unavailable in current staff scope", ErrStaffNotFound)
		}
		return err
	})
	return result, err
}

func (s Operations) ListTasks(ctx context.Context, c Credentials, query string) (directoryPage[OperatorTask], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "operator_task")
	if err != nil {
		return directoryPage[OperatorTask]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "operator_task", cursor, readTaskPage, limit, func(v OperatorTask) value.ID { return v.ID })
}
