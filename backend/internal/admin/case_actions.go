package admin

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxStaffCaseVersion = cases.MaxVersion

var (
	staffCaseVersionConflict = &staffProblem{409, "VERSION_CONFLICT", 0}
	staffTransitionDenied    = &staffProblem{409, "TRANSITION_NOT_ALLOWED", 0}
)

type staffCaseCommand struct {
	Version       int64  `json:"-"`
	Reason        string `json:"reason"`
	ResponderID   string `json:"responder_id"`
	Replace       bool   `json:"replace_active_assignment"`
	Event         string `json:"event"`
	Outcome       string `json:"outcome"`
	Note          string `json:"outcome_note"`
	CancelReason  string `json:"cancel_reason"`
	TargetID      string `json:"target_case_id"`
	TargetVersion int64  `json:"target_version"`
}

// execute runs after session authentication. Keep audit and projection in
// the same transaction as the mutation, including on idempotent replay.
func (cmd staffCaseCommand) execute(ctx context.Context, tx pgx.Tx, actor staffPrincipal, action string, id pgtype.UUID, request directoryRequest) ([]json.RawMessage, error) {
	if action != "compare" {
		if err := requireDirectoryStepUp(ctx, tx, actor, "case"); err != nil {
			return nil, err
		}
	}
	scope := scopeDirectory(actor.Roles)
	var err error
	var assigneeScoped bool
	var replay pgtype.UUID
	if action == "assign" {
		assigneeScoped, replay, err = prepareStaffAssignment(ctx, tx, actor, scope, id, readUUID(cmd.ResponderID), request)
		if err != nil {
			return nil, err
		}
	}
	ids := []pgtype.UUID{id}
	target := readUUID(cmd.TargetID)
	if target.Valid {
		ids = append(ids, target)
	}
	rows, err := lockStaffCases(ctx, tx, actor, action != "compare", ids...)
	if err != nil {
		return nil, err
	}
	audit := func(caseID pgtype.UUID, kind, reason string) auditEntry {
		return auditEntry{ActorID: actor.AccountID, TargetID: caseID, RegionID: rows[caseID].RegionID, Action: kind, TargetType: "case", Reason: reason}
	}
	if action != "compare" {
		if action != "assign" {
			replay, err = request.replay(ctx, tx, actor.AccountID)
			if err != nil {
				return nil, err
			}
		}
		if !replay.Valid {
			if action == "assign" && !assigneeScoped {
				return nil, denyDirectory(ctx, tx, actor, "responder", "Responder unavailable in current staff scope", errStaffNotFound)
			}
			if err := applyStaffCase(ctx, tx, action, cmd, rows[id], rows[target], actor.AccountID); err != nil {
				return nil, err
			}
			kind := "change_status"
			if action == "assign" || action == "release" {
				kind = "change_assignment"
			}
			if err := request.record(ctx, tx, id, audit(id, kind, cmd.Reason)); err != nil {
				return nil, err
			}
			if target.Valid {
				if err := insertAudit(ctx, tx, audit(target, kind, cmd.Reason)); err != nil {
					return nil, err
				}
			}
		}
	}
	results := make([]json.RawMessage, 0, len(ids))
	for _, caseID := range ids {
		reason := "Current case projection after staff action"
		if action == "compare" {
			reason = cmd.Reason
		}
		if err := insertAudit(ctx, tx, audit(caseID, "read_private", reason)); err != nil {
			return nil, err
		}
		view, err := readStaffCase(ctx, tx, caseID, scope)
		if err != nil {
			return nil, err
		}
		results = append(results, view)
	}
	return results, nil
}

func prepareStaffAssignment(ctx context.Context, tx pgx.Tx, actor staffPrincipal, scope directoryScope, id, candidate pgtype.UUID, request directoryRequest) (bool, pgtype.UUID, error) {
	assigneeScoped, err := lockStaffCandidate(ctx, tx, scope, candidate)
	if err != nil {
		return false, pgtype.UUID{}, err
	}
	// Preserve the case scope check before replay and recheck scope under the case row lock.
	var caseScoped bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM public.cases WHERE id=$1 AND ($2::boolean OR region_id=ANY($3::uuid[]))
	)`, id, scope.global, scope.regions).Scan(&caseScoped)
	if err != nil {
		return false, pgtype.UUID{}, err
	}
	if !caseScoped {
		return false, pgtype.UUID{}, denyDirectory(ctx, tx, actor, "case", "Case unavailable in current staff scope", errStaffNotFound)
	}
	replay, err := request.replay(ctx, tx, actor.AccountID)
	if err != nil || replay.Valid || !assigneeScoped {
		return assigneeScoped, replay, err
	}
	err = cases.LockCaseInteractionPair(ctx, sqlc.New(tx), id, candidate)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, pgtype.UUID{}, denyDirectory(ctx, tx, actor, "case", "Case unavailable in current staff scope", errStaffNotFound)
	}
	return true, replay, err
}

// Grant creation locks the account, profile, interaction pair and case in that order.
// Resolve scope again after the profile lock when a region change raced the first read.
func lockStaffCandidate(ctx context.Context, tx pgx.Tx, scope directoryScope, id pgtype.UUID) (bool, error) {
	var candidate pgtype.UUID
	err := tx.QueryRow(ctx, "SELECT a.id"+scopedResponderProfile+" FOR SHARE OF a NOWAIT", id, scope.global, scope.regions).Scan(&candidate)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = tx.QueryRow(ctx, "SELECT p.user_id"+scopedResponderProfile+" FOR UPDATE OF p", id, scope.global, scope.regions).Scan(&candidate)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func applyStaffCase(ctx context.Context, tx pgx.Tx, action string, cmd staffCaseCommand, source, target lockedStaffCase, actor pgtype.UUID) error {
	if action == "assign" {
		err := cases.AppointResponder(ctx, tx, cases.StaffAssignment{
			CaseID: source.ID, ActorID: actor, ResponderID: readUUID(cmd.ResponderID),
			Status: source.Status, Version: source.Version, ExpectedVersion: cmd.Version, Replace: cmd.Replace,
		})
		if errors.Is(err, cases.ErrAssignmentDenied) {
			return denyDirectory(ctx, tx, staffPrincipal{AccountID: actor}, "case", "Responder ineligible for case assignment", errAccessDenied)
		}
		return err
	}
	q := sqlc.New(tx)
	active, err := q.ReadActiveCaseAssignment(ctx, source.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if source.Version != cmd.Version || (target.ID.Valid && target.Version != cmd.TargetVersion) {
		return staffCaseVersionConflict
	}
	if source.Version == maxStaffCaseVersion || target.Version == maxStaffCaseVersion {
		return staffTransitionDenied
	}
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return err
	}
	assigned := source.Status == "accepted" || source.Status == "in_progress"
	if active.ID.Valid != assigned {
		return staffTransitionDenied
	}
	terminal := source.Status == "completed" || source.Status == "cancelled"
	if terminal != (action == "reopen") {
		return staffTransitionDenied
	}
	switch action {
	case "release":
		if !assigned {
			return staffTransitionDenied
		}
		return cases.ReleaseCaseLifecycle(ctx, tx, source.ID, active.ID, actor, cmd.Reason, at)
	case "progress":
		if !assigned {
			return staffTransitionDenied
		}
		return cases.RecordLifecycleProgress(ctx, q, cases.LifecycleProgress{CaseID: source.ID, AssignmentID: active.ID, ActorID: actor, Event: cmd.Event, Status: source.Status, At: at})
	case "reopen":
		return cases.ReopenCaseLifecycle(ctx, q, source.ID, actor, at)
	case "merge":
		if target.Status != "open" && target.Status != "accepted" && target.Status != "in_progress" {
			return staffTransitionDenied
		}
	}
	closure := cases.LifecycleClosure{CaseID: source.ID, AssignmentID: active.ID, ActorID: actor, Outcome: cmd.Outcome, Note: cmd.Note, CancelReason: cmd.CancelReason, EndReason: action, At: at}
	if action == "merge" {
		closure.CancelReason = "duplicate"
		closure.DuplicateOfID = target.ID
	}
	if err := cases.CloseCaseLifecycle(ctx, q, closure); err != nil {
		return err
	}
	if action != "merge" {
		return nil
	}
	if err := q.ApplyLifecycleProgress(ctx, sqlc.ApplyLifecycleProgressParams{CaseID: target.ID, Status: target.Status, At: at}); err != nil {
		return err
	}
	return staffCaseNotice(ctx, q, sqlc.InsertLifecycleEventParams{
		CaseID: target.ID, ActorID: actor, Type: "case_updated", Visibility: "participant", At: at,
	}, "case_updated")
}

func staffCaseNotice(ctx context.Context, q *sqlc.Queries, input sqlc.InsertLifecycleEventParams, kind string) error {
	event, err := q.InsertLifecycleEvent(ctx, input)
	if err != nil {
		return err
	}
	return q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: kind, At: input.At})
}
