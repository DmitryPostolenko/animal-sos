package application

import (
	"context"
	"crypto/hmac"
	"errors"
	"regexp"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	ErrStaffNotFound      = &Failure{Code: "NOT_FOUND"}
	errStaffRoleConflict  = &Failure{Code: "STAFF_ROLE_CONFLICT"}
	errLastActiveAdmin    = &Failure{Code: "LAST_ACTIVE_ADMIN"}
	errStaffRoleKeyReused = &Failure{Code: "IDEMPOTENCY_KEY_REUSED"}
	StaffRoleKeyPattern   = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")
)

type RoleGrant struct {
	ID         value.ID   `json:"id"`
	UserID     value.ID   `json:"user_id"`
	Role       string     `json:"role"`
	RegionID   value.ID   `json:"region_id"`
	AssignedAt *time.Time `json:"assigned_at"`
	RevokedAt  *time.Time `json:"-"`
}

type StaffRoleCommand struct {
	UserID   value.ID
	GrantID  value.ID
	Role     string
	RegionID value.ID
	Reason   string
}

func denyStaffRoleChange(ctx context.Context, tx GrantsStore, actorID value.ID, denial error, reason string) error {
	if err := insertAudit(ctx, tx, auditEntry{
		ActorID: actorID, Action: "deny_access", TargetType: "staff_grant", Reason: reason,
	}); err != nil {
		return err
	}
	return denial
}

func changeStaffRole(
	ctx context.Context, tx GrantsStore, actorID value.ID, action string, command StaffRoleCommand, keyDigest, commandDigest []byte,
) (RoleGrant, error) {
	accountStatus, err := tx.LockRoleAccount(ctx, command.UserID)
	if errors.Is(err, value.ErrMissing) {
		return RoleGrant{}, ErrStaffNotFound
	}
	if err != nil {
		return RoleGrant{}, err
	}
	var grant RoleGrant
	if action == "grant_role" {
		if accountStatus != "active" {
			return RoleGrant{}, ErrStaffNotFound
		}
		if command.RegionID.Valid {
			_, err := tx.CheckRoleRegion(ctx, command.RegionID)
			if errors.Is(err, value.ErrMissing) {
				return RoleGrant{}, ErrStaffNotFound
			}
			if err != nil {
				return RoleGrant{}, err
			}
		}
	} else {
		grant, err = readStaffRole(ctx, tx, command.GrantID, command.UserID)
		if err != nil {
			return RoleGrant{}, err
		}
	}

	if err := tx.ExpireRoleRequest(ctx, actorID, action, keyDigest); err != nil {
		return RoleGrant{}, err
	}
	var recordedDigest []byte
	var resultID value.ID
	roleRequestData, err := tx.RoleRequest(ctx, actorID, action, keyDigest)
	recordedDigest = roleRequestData.RecordedDigest
	resultID = roleRequestData.ResultID
	switch {
	case err == nil:
		if !hmac.Equal(recordedDigest, commandDigest) {
			return RoleGrant{}, errStaffRoleKeyReused
		}
		if action == "revoke_role" {
			return grant, nil
		}
		result, err := readStaffRole(ctx, tx, resultID, command.UserID)
		if err == nil && result.RevokedAt != nil {
			return RoleGrant{}, ErrStaffNotFound
		}
		return result, err
	case !errors.Is(err, value.ErrMissing):
		return RoleGrant{}, err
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
		return RoleGrant{}, err
	}
	if err := tx.SaveRoleRequest(ctx, SaveRoleRequestParams{
		ActorID:       actorID,
		Action:        action,
		KeyDigest:     keyDigest,
		CommandDigest: commandDigest,
		ID:            grant.ID,
	}); err != nil {
		return RoleGrant{}, err
	}
	// Free-text reasons may contain private data. Keep only a keyed command
	// digest for replay and a controlled operational reason in the audit.
	err = insertAudit(ctx, tx, auditEntry{
		ActorID: actorID, Action: action, TargetType: "staff_grant", TargetID: grant.ID, RegionID: grant.RegionID, Reason: safeReason,
	})
	return grant, err
}

func readStaffRole(ctx context.Context, tx GrantsStore, grantID, userID value.ID) (RoleGrant, error) {
	grant, err := tx.ReadRole(ctx, grantID, userID)
	if errors.Is(err, value.ErrMissing) {
		return RoleGrant{}, ErrStaffNotFound
	}
	return grant, err
}

func createStaffRole(ctx context.Context, tx GrantsStore, command StaffRoleCommand) (RoleGrant, error) {
	grant, err := tx.CreateRole(ctx, command.UserID, command.Role, command.RegionID)
	if errors.Is(err, value.ErrMissing) {
		return RoleGrant{}, errStaffRoleConflict
	}
	return grant, err
}

func revokeStaffRole(ctx context.Context, tx GrantsStore, grant RoleGrant, accountStatus string) error {
	if grant.RevokedAt != nil {
		return errStaffRoleConflict
	}
	if grant.Role == "admin" && accountStatus == "active" {
		_, err := tx.LockOtherAdmins(ctx, grant.UserID)
		if errors.Is(err, value.ErrMissing) {
			return errLastActiveAdmin
		}
		if err != nil {
			return err
		}
	}
	if err := tx.RevokeRole(ctx, grant.ID); err != nil {
		return err
	}
	if err := tx.RevokeSessions(ctx, grant.UserID); err != nil {
		return err
	}
	return tx.ClearPendingSessions(ctx, grant.UserID)
}

func (s Grants) ApplyRoleChange(
	ctx context.Context,
	credentials Credentials,
	action string,
	command StaffRoleCommand,
	keyDigest []byte,
	commandDigest []byte,
) (RoleGrant, error) {
	var result RoleGrant
	err := s.Work(ctx, func(ctx context.Context, tx GrantsStore) error {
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
		if actor.StepUpUntil == nil {
			return denyStaffRoleChange(ctx, tx, actor.AccountID, errStepUpRequired, "Fresh staff authentication required")
		}
		fresh, err := tx.CheckStepUp(ctx, actor.StepUpUntil)
		if err != nil {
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
