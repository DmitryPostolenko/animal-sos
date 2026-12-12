package application

import (
	"context"
	"encoding/json"
	"errors"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const MaxStaffCaseVersion = cases.MaxVersion

var (
	staffCaseVersionConflict = &Failure{Code: "VERSION_CONFLICT"}
	staffTransitionDenied    = &Failure{Code: "TRANSITION_NOT_ALLOWED"}
)

type StaffCaseCommand struct {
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
func (cmd StaffCaseCommand) execute(ctx context.Context, tx CaseworkStore, ops cases.StaffOperations, actor Principal, action string, id value.ID, request Request) ([]json.RawMessage, error) {
	if action != "compare" {
		if err := requireDirectoryStepUp(ctx, tx, actor, "case"); err != nil {
			return nil, err
		}
	}
	scope := scopeDirectory(actor.Roles)
	var err error
	var assigneeScoped bool
	var replay value.ID
	if action == "assign" {
		assigneeScoped, replay, err = prepareStaffAssignment(ctx, tx, ops, actor, scope, id, ParseID(cmd.ResponderID), request)
		if err != nil {
			return nil, err
		}
	}
	ids := []value.ID{id}
	target := ParseID(cmd.TargetID)
	if target.Valid {
		ids = append(ids, target)
	}
	rows, err := lockStaffCases(ctx, tx, actor, action != "compare", ids...)
	if err != nil {
		return nil, err
	}
	audit := func(caseID value.ID, kind, reason string) auditEntry {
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
				return nil, denyDirectory(ctx, tx, actor, "responder", "Responder unavailable in current staff scope", ErrStaffNotFound)
			}
			if err := applyStaffCase(ctx, tx, ops, action, cmd, rows[id], rows[target], actor.AccountID); err != nil {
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

func prepareStaffAssignment(ctx context.Context, tx CaseworkStore, ops cases.StaffOperations, actor Principal, scope directoryScope, id, candidate value.ID, request Request) (bool, value.ID, error) {
	assigneeScoped, err := lockStaffCandidate(ctx, tx, scope, candidate)
	if err != nil {
		return false, value.ID{}, err
	}
	// Preserve the case scope check before replay and recheck scope under the case row lock.
	var caseScoped bool
	caseScoped, err = tx.Cases().CheckCaseScope(ctx, id, scope.global, scope.regions)
	if err != nil {
		return false, value.ID{}, err
	}
	if !caseScoped {
		return false, value.ID{}, denyDirectory(ctx, tx, actor, "case", "Case unavailable in current staff scope", ErrStaffNotFound)
	}
	replay, err := request.replay(ctx, tx, actor.AccountID)
	if err != nil || replay.Valid || !assigneeScoped {
		return assigneeScoped, replay, err
	}
	err = ops.LockPair(ctx, id, candidate)
	if errors.Is(err, cases.ErrNotFound) {
		return false, value.ID{}, denyDirectory(ctx, tx, actor, "case", "Case unavailable in current staff scope", ErrStaffNotFound)
	}
	return true, replay, err
}

// Grant creation locks the account, profile, interaction pair and case in that order.
// Resolve scope again after the profile lock when a region change raced the first read.
func lockStaffCandidate(ctx context.Context, tx CaseworkStore, scope directoryScope, id value.ID) (bool, error) {
	_, err := tx.Applicants().LockCandidateAccount(ctx, id, scope.global, scope.regions)
	if errors.Is(err, value.ErrMissing) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = tx.Applicants().LockCandidateProfile(ctx, id, scope.global, scope.regions)
	if errors.Is(err, value.ErrMissing) {
		return false, nil
	}
	return err == nil, err
}

func applyStaffCase(ctx context.Context, tx CaseworkStore, ops cases.StaffOperations, action string, cmd StaffCaseCommand, source, target lockedStaffCase, actor value.ID) error {
	if action == "assign" {
		err := ops.Appoint(ctx, cases.StaffAssignment{
			CaseID: source.ID, ActorID: actor, ResponderID: ParseID(cmd.ResponderID),
			Status: source.Status, Version: source.Version, ExpectedVersion: cmd.Version, Replace: cmd.Replace,
		})
		if errors.Is(err, cases.ErrAssignmentDenied) {
			return denyDirectory(ctx, tx, Principal{AccountID: actor}, "case", "Responder ineligible for case assignment", errAccessDenied)
		}
		return err
	}
	return ops.Transition(ctx, cases.StaffLifecycle{
		Source: cases.LockedCase{ID: source.ID, Status: source.Status, Version: source.Version, ExpectedVersion: cmd.Version},
		Target: cases.LockedCase{ID: target.ID, Status: target.Status, Version: target.Version, ExpectedVersion: cmd.TargetVersion},
		Actor:  actor, Action: action, Event: cmd.Event, Outcome: cmd.Outcome, Note: cmd.Note,
		CancelReason: cmd.CancelReason, Reason: cmd.Reason,
	})
}
