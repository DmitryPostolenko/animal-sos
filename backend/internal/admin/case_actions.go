package admin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxStaffCaseVersion = 9007199254740991

var (
	staffCaseVersionConflict = &staffProblem{409, "VERSION_CONFLICT", 0}
	staffTransitionDenied    = &staffProblem{409, "TRANSITION_NOT_ALLOWED", 0}
	staffCaseAssigned        = &staffProblem{409, "CASE_ALREADY_ASSIGNED", 0}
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

func readStaffCaseCommand(c *gin.Context, action string) (staffCaseCommand, error) {
	var cmd staffCaseCommand
	fields := []string{"reason"}
	var optional []string
	switch action {
	case "assign":
		fields = append(fields, "responder_id")
		optional = []string{"replace_active_assignment"}
	case "progress":
		fields = append(fields, "event")
	case "complete":
		fields = append(fields, "outcome", "outcome_note")
	case "cancel":
		fields = append(fields, "cancel_reason")
	case "compare":
		fields = append(fields, "target_case_id")
	case "merge":
		fields = append(fields, "target_case_id", "target_version")
	}
	if !readDirectoryObject(c, 8192, fields, optional, nil, &cmd) {
		return cmd, errInvalidInput
	}
	var ok bool
	cmd.Reason, ok = cleanDirectoryText(cmd.Reason, 500)
	if !ok {
		return cmd, errInvalidInput
	}
	if action == "assign" {
		id := readUUID(cmd.ResponderID)
		if !id.Valid {
			return cmd, errInvalidInput
		}
		cmd.ResponderID = id.String()
	}
	if action == "compare" || action == "merge" {
		id := readUUID(cmd.TargetID)
		if !id.Valid || id == readUUID(c.Param("id")) {
			return cmd, errInvalidInput
		}
		cmd.TargetID = id.String()
	}
	if action == "merge" && (cmd.TargetVersion < 1 || cmd.TargetVersion > maxStaffCaseVersion) {
		return cmd, errInvalidInput
	}
	if action == "cancel" && !slices.Contains([]string{"duplicate", "mistake", "withdrawn", "policy_violation", "other"}, cmd.CancelReason) {
		return cmd, errInvalidInput
	}
	if action == "progress" && !slices.Contains([]string{"departed", "arrived", "animal_located", "animal_secured", "specialist_requested", "handover_recorded"}, cmd.Event) {
		return cmd, errInvalidInput
	}
	if action == "complete" {
		cmd.Note = strings.TrimSpace(cmd.Note)
		if !slices.Contains([]string{"assistance_provided", "handed_over", "not_found", "resolved_without_intervention", "deceased", "other"}, cmd.Outcome) ||
			cmd.Note == "" || strings.ContainsRune(cmd.Note, 0) || utf8.RuneCountInString(cmd.Note) > 1000 {
			return cmd, errInvalidInput
		}
	}
	if action != "compare" {
		var err error
		cmd.Version, err = cases.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
		return cmd, err
	}
	return cmd, nil
}

func writeStaffCaseError(c *gin.Context, err error) {
	var problem *staffProblem
	if !errors.As(err, &problem) {
		if status, code := cases.LifecycleProblem(err); status != 0 {
			err = &staffProblem{status, code, 0}
		}
	}
	writeStaffError(c, err)
}

func (s *Service) staffCaseAction(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := readUUID(c.Param("id"))
		if !id.Valid || c.Request.URL.RawQuery != "" {
			writeStaffError(c, errInvalidInput)
			return
		}
		cmd, err := readStaffCaseCommand(c, action)
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		var request directoryRequest
		if action != "compare" {
			// Include both expected versions in the fingerprint, including the header version.
			request, err = s.newDirectoryRequest(c, "case_"+action, id, struct {
				Version int64
				Body    staffCaseCommand
			}{cmd.Version, cmd})
			if err != nil {
				writeStaffError(c, err)
				return
			}
		}
		ctx := c.Request.Context()
		var result any
		err = s.tx(ctx, func(tx pgx.Tx) error {
			actor, err := s.fullStaff(c, tx, true)
			if err != nil {
				return err
			}
			if action != "compare" {
				if err := requireDirectoryStepUp(ctx, tx, actor, "case"); err != nil {
					return err
				}
			}
			scope := scopeDirectory(actor.Roles)
			var assigneeScoped bool
			var replay pgtype.UUID
			if action == "assign" {
				assigneeScoped, replay, err = prepareStaffAssignment(ctx, tx, actor, scope, id, readUUID(cmd.ResponderID), request)
				if err != nil {
					return err
				}
			}
			ids := []pgtype.UUID{id}
			target := readUUID(cmd.TargetID)
			if target.Valid {
				ids = append(ids, target)
			}
			rows, err := lockStaffCases(ctx, tx, actor, action != "compare", ids...)
			if err != nil {
				return err
			}
			audit := func(caseID pgtype.UUID, kind, reason string) auditEntry {
				return auditEntry{ActorID: actor.AccountID, TargetID: caseID, RegionID: rows[caseID].RegionID, Action: kind, TargetType: "case", Reason: reason}
			}
			if action != "compare" {
				if action != "assign" {
					replay, err = request.replay(ctx, tx, actor.AccountID)
					if err != nil {
						return err
					}
				}
				if !replay.Valid {
					if action == "assign" && !assigneeScoped {
						return denyDirectory(ctx, tx, actor, "responder", "Responder unavailable in current staff scope", errStaffNotFound)
					}
					if err := applyStaffCase(ctx, tx, action, cmd, rows[id], rows[target], actor.AccountID); err != nil {
						return err
					}
					kind := "change_status"
					if action == "assign" || action == "release" {
						kind = "change_assignment"
					}
					if err := request.record(ctx, tx, id, audit(id, kind, cmd.Reason)); err != nil {
						return err
					}
					if target.Valid {
						if err := insertAudit(ctx, tx, audit(target, kind, cmd.Reason)); err != nil {
							return err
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
					return err
				}
				view, err := readStaffCase(ctx, tx, caseID, scope)
				if err != nil {
					return err
				}
				results = append(results, view)
			}
			if target.Valid {
				result = gin.H{"source": results[0], "target": results[1]}
			} else {
				result = results[0]
			}
			return nil
		})
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		c.JSON(200, result)
	}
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
	q := sqlc.New(tx)
	active, err := q.ReadActiveCaseAssignment(ctx, source.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if action == "assign" && active.ID.Valid && !cmd.Replace {
		return staffCaseAssigned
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
	case "assign":
		candidate := readUUID(cmd.ResponderID)
		if active.ID.Valid && active.ResponderID == candidate {
			return staffCaseAssigned
		}
		allowed, err := q.MayClaimCase(ctx, sqlc.MayClaimCaseParams{CaseID: source.ID, ResponderID: candidate})
		if err != nil {
			return err
		}
		if !allowed {
			return denyDirectory(ctx, tx, staffPrincipal{AccountID: actor}, "case", "Responder ineligible for case assignment", errAccessDenied)
		}
		return assignStaffCase(ctx, q, source.ID, candidate, active.ID, actor, at)
	case "release":
		if !assigned {
			return staffTransitionDenied
		}
		return cases.ReleaseCaseLifecycle(ctx, q, source.ID, active.ID, actor, cmd.Reason, at)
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

func assignStaffCase(ctx context.Context, q *sqlc.Queries, id, candidate, previous, actor pgtype.UUID, at pgtype.Timestamptz) error {
	if previous.Valid {
		n, err := q.EndCaseAssignment(ctx, sqlc.EndCaseAssignmentParams{ID: previous, EndedAt: at, EndReason: pgtype.Text{String: "staff_reassignment", Valid: true}})
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("locked staff assignment missing")
		}
		if err := staffCaseNotice(ctx, q, sqlc.InsertLifecycleEventParams{
			CaseID: id, ActorID: actor, AssignmentID: previous, Type: "assignment_released", Visibility: "public", At: at,
		}, "case_assignment_released"); err != nil {
			return err
		}
	}
	assignment, err := q.InsertCaseAssignment(ctx, sqlc.InsertCaseAssignmentParams{CaseID: id, ResponderID: candidate, StartedAt: at})
	if err != nil {
		return err
	}
	if err := q.ApplyAssignmentTransition(ctx, sqlc.ApplyAssignmentTransitionParams{ID: id, Status: "accepted", At: at}); err != nil {
		return err
	}
	return staffCaseNotice(ctx, q, sqlc.InsertLifecycleEventParams{
		CaseID: id, ActorID: actor, AssignmentID: assignment, Type: "assigned", Visibility: "public", At: at,
	}, "case_assigned")
}

func staffCaseNotice(ctx context.Context, q *sqlc.Queries, input sqlc.InsertLifecycleEventParams, kind string) error {
	event, err := q.InsertLifecycleEvent(ctx, input)
	if err != nil {
		return err
	}
	return q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: kind, At: input.At})
}
