package admin

import (
	"context"
	"crypto/hmac"
	"errors"
	"net/http"
	"regexp"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	errStaffNotFound      = &staffProblem{status: http.StatusNotFound, code: "NOT_FOUND"}
	errStaffRoleConflict  = &staffProblem{status: http.StatusConflict, code: "STAFF_ROLE_CONFLICT"}
	errLastActiveAdmin    = &staffProblem{status: http.StatusConflict, code: "LAST_ACTIVE_ADMIN"}
	errStaffRoleKeyReused = &staffProblem{status: http.StatusConflict, code: "IDEMPOTENCY_KEY_REUSED"}
	staffRoleKeyPattern   = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")
)

type staffRole struct {
	ID         pgtype.UUID        `json:"id"`
	UserID     pgtype.UUID        `json:"user_id"`
	Role       string             `json:"role"`
	RegionID   pgtype.UUID        `json:"region_id"`
	AssignedAt pgtype.Timestamptz `json:"assigned_at"`
	RevokedAt  pgtype.Timestamptz `json:"-"`
}

type staffRoleCommand struct {
	UserID   pgtype.UUID
	GrantID  pgtype.UUID
	Role     string
	RegionID pgtype.UUID
	Reason   string
}

func denyStaffRoleChange(ctx context.Context, tx pgx.Tx, actorID pgtype.UUID, denial error, reason string) error {
	if err := insertAudit(ctx, tx, auditEntry{
		ActorID: actorID, Action: "deny_access", TargetType: "staff_grant", Reason: reason,
	}); err != nil {
		return err
	}
	return denial
}

func changeStaffRole(
	ctx context.Context, tx pgx.Tx, actorID pgtype.UUID, action string, command staffRoleCommand, keyDigest, commandDigest []byte,
) (staffRole, error) {
	var accountStatus string
	err := postgres.LockRoleAccount(ctx, tx, command.UserID).Scan(&accountStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return staffRole{}, errStaffNotFound
	}
	if err != nil {
		return staffRole{}, err
	}
	var grant staffRole
	if action == "grant_role" {
		if accountStatus != "active" {
			return staffRole{}, errStaffNotFound
		}
		if command.RegionID.Valid {
			var regionID pgtype.UUID
			err := postgres.CheckRoleRegion(ctx, tx, command.RegionID).Scan(&regionID)
			if errors.Is(err, pgx.ErrNoRows) {
				return staffRole{}, errStaffNotFound
			}
			if err != nil {
				return staffRole{}, err
			}
		}
	} else {
		grant, err = readStaffRole(ctx, tx, command.GrantID, command.UserID)
		if err != nil {
			return staffRole{}, err
		}
	}

	if _, err := postgres.ExpireRoleRequest(ctx, tx, actorID, action, keyDigest); err != nil {
		return staffRole{}, err
	}
	var recordedDigest []byte
	var resultID pgtype.UUID
	err = postgres.RoleRequest(ctx, tx, actorID, action, keyDigest).Scan(&recordedDigest, &resultID)
	switch {
	case err == nil:
		if !hmac.Equal(recordedDigest, commandDigest) {
			return staffRole{}, errStaffRoleKeyReused
		}
		if action == "revoke_role" {
			return grant, nil
		}
		result, err := readStaffRole(ctx, tx, resultID, command.UserID)
		if err == nil && result.RevokedAt.Valid {
			return staffRole{}, errStaffNotFound
		}
		return result, err
	case !errors.Is(err, pgx.ErrNoRows):
		return staffRole{}, err
	}

	var safeReason string
	if action == "grant_role" {
		grant, err = createStaffRole(ctx, tx, command)
		safeReason = "Manual staff role grant"
	} else {
		err = revokeStaffRole(ctx, tx, grant, accountStatus)
		safeReason = "Manual staff role revocation"
	}
	if err != nil {
		return staffRole{}, err
	}
	if _, err := postgres.SaveRoleRequest(ctx, tx, postgres.SaveRoleRequestParams{
		ActorID:       actorID,
		Action:        action,
		KeyDigest:     keyDigest,
		CommandDigest: commandDigest,
		ID:            grant.ID,
	}); err != nil {
		return staffRole{}, err
	}
	// Free-text reasons may contain private data. Keep only a keyed command
	// digest for replay and a controlled operational reason in the audit.
	err = insertAudit(ctx, tx, auditEntry{
		ActorID: actorID, Action: action, TargetType: "staff_grant", TargetID: grant.ID, RegionID: grant.RegionID, Reason: safeReason,
	})
	return grant, err
}

func readStaffRole(ctx context.Context, tx pgx.Tx, grantID, userID pgtype.UUID) (staffRole, error) {
	var grant staffRole
	err := postgres.ReadRole(ctx, tx, grantID, userID).
		Scan(&grant.ID, &grant.UserID, &grant.Role, &grant.RegionID, &grant.AssignedAt, &grant.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return staffRole{}, errStaffNotFound
	}
	return grant, err
}

func createStaffRole(ctx context.Context, tx pgx.Tx, command staffRoleCommand) (staffRole, error) {
	var grant staffRole
	err := postgres.CreateRole(ctx, tx, command.UserID, command.Role, command.RegionID).
		Scan(&grant.ID, &grant.UserID, &grant.Role, &grant.RegionID, &grant.AssignedAt, &grant.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return staffRole{}, errStaffRoleConflict
	}
	return grant, err
}

func revokeStaffRole(ctx context.Context, tx pgx.Tx, grant staffRole, accountStatus string) error {
	if grant.RevokedAt.Valid {
		return errStaffRoleConflict
	}
	if grant.Role == "admin" && accountStatus == "active" {
		var anotherAdmin pgtype.UUID
		err := postgres.LockOtherAdmins(ctx, tx, grant.UserID).Scan(&anotherAdmin)
		if errors.Is(err, pgx.ErrNoRows) {
			return errLastActiveAdmin
		}
		if err != nil {
			return err
		}
	}
	if _, err := postgres.RevokeRole(ctx, tx, grant.ID); err != nil {
		return err
	}
	if _, err := postgres.RevokeSessions(ctx, tx, grant.UserID); err != nil {
		return err
	}
	_, err := postgres.ClearPendingSessions(ctx, tx, grant.UserID)
	return err
}

func (s *Service) applyRoleChange(
	ctx context.Context,
	credentials staffCredentials,
	action string,
	command staffRoleCommand,
	keyDigest []byte,
	commandDigest []byte,
) (staffRole, error) {
	var result staffRole
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockStaffRoleChanges(ctx, tx); err != nil {
			return err
		}
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if !hasGlobalStaffRole(actor.Roles) {
			return denyStaffRoleChange(ctx, tx, actor.AccountID, errAccessDenied, "Global administrator grant required")
		}
		if !actor.StepUpUntil.Valid {
			return denyStaffRoleChange(ctx, tx, actor.AccountID, errStepUpRequired, "Fresh staff authentication required")
		}
		var fresh bool
		if err := postgres.CheckStepUp(ctx, tx, actor.StepUpUntil).Scan(&fresh); err != nil {
			return err
		}
		if !fresh {
			return denyStaffRoleChange(ctx, tx, actor.AccountID, errStepUpRequired, "Fresh staff authentication required")
		}
		result, err = changeStaffRole(ctx, tx, actor.AccountID, action, command, keyDigest, commandDigest)
		return err
	})
	return result, err
}
