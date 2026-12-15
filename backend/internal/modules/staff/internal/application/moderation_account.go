package application

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type moderationAccount struct {
	ID          value.ID   `json:"id"`
	Status      string     `json:"status"`
	DisplayName *string    `json:"display_name"`
	Locale      *string    `json:"locale"`
	CreatedAt   *time.Time `json:"created_at"`
	region      value.ID
}

func lockModerationAccount(ctx context.Context, tx ModerationStore, actor Principal, id value.ID, operational bool) (moderationAccount, error) {
	var account moderationAccount
	lockModerationAccountRow, err := tx.Accounts().LockModerationAccount(ctx, id)
	account.ID = lockModerationAccountRow.ID
	account.Status = lockModerationAccountRow.Status
	account.DisplayName = lockModerationAccountRow.DisplayName
	account.Locale = lockModerationAccountRow.Locale
	account.CreatedAt = lockModerationAccountRow.CreatedAt
	if errors.Is(err, value.ErrMissing) {
		return account, denyDirectory(ctx, tx, actor, "user", "Account unavailable in current staff scope", ErrStaffNotFound)
	}
	if err != nil {
		return account, err
	}

	scope := scopeDirectory(actor.Roles)
	account.region, err = tx.Accounts().AccountRegion(ctx, id, operational, scope.global, scope.regions)
	if errors.Is(err, value.ErrMissing) {
		if !operational && scope.global {
			return account, nil
		}
		return account, denyDirectory(ctx, tx, actor, "user", "Account unavailable in current staff scope", ErrStaffNotFound)
	}
	return account, err
}

func checkModerationStaffTarget(ctx context.Context, tx ModerationStore, actor Principal, account moderationAccount, next string) error {
	grants, err := tx.Accounts().CheckStaffGrants(ctx, account.ID)
	if err != nil {
		return err
	}
	if grants.Staff && !hasGlobalStaffRole(actor.Roles) {
		return denyDirectory(ctx, tx, actor, "user", "Account status requires administrator authority", errAccessDenied)
	}
	if grants.AdminTarget && account.Status == "active" && next == "suspended" && !grants.OtherActiveAdmin {
		return errLastActiveAdmin
	}
	return nil
}

func (s Moderation) suspendAccountCoordination(ctx context.Context, tx ModerationStore, actor Principal, target value.ID) error {
	items, err := tx.Accounts().CoordinatedCases(ctx, target)
	if err != nil {
		return err
	}
	scope := scopeDirectory(actor.Roles)
	for _, item := range items {
		if !scope.allows(item.RegionID) {
			return denyDirectory(ctx, tx, actor, "user", "Active coordination outside staff scope", errAccessDenied)
		}
		if item.Version == MaxStaffCaseVersion {
			return staffTransitionDenied
		}
	}
	q := tx.Cases()
	at, err := q.Clock(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		assignment, err := q.Assignment(ctx, item.ID)
		if err != nil && !errors.Is(err, value.ErrMissing) {
			return err
		}
		if assignment.Valid {
			if err := tx.Lifecycle().Revoke(ctx, item.ID, assignment, actor.AccountID, cases.ParticipantSuspended, at); err != nil {
				return err
			}
		} else if err := q.Handoff(ctx, item.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s Moderation) ModerationAccountDetail(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
) (moderationAccount, error) {
	var result moderationAccount
	err := s.Work(ctx, func(ctx context.Context, tx ModerationStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		result, err = lockModerationAccount(ctx, tx, actor, id, false)
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: result.region,
			TargetType: "user", Action: "read_private", Reason: "Staff account summary read"})
	})
	return result, err
}

func (s Moderation) ModerationContact(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	reason string,
) (string, error) {
	var email string
	err := s.Work(ctx, func(ctx context.Context, tx ModerationStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "user"); err != nil {
			return err
		}
		account, err := lockModerationAccount(ctx, tx, actor, id, true)
		if err != nil {
			return err
		}
		email, err = tx.Accounts().ContactEmail(ctx, id)
		if errors.Is(err, value.ErrMissing) {
			return denyDirectory(ctx, tx, actor, "user", "Verified account contact unavailable", ErrStaffNotFound)
		}
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: account.region,
			TargetType: "user", Action: "read_private", Reason: reason})
	})
	return email, err
}

func (s Moderation) ModerationBlocks(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	cursor string,
	limit int,
) (directoryPage[moderation.StaffBlock], error) {
	result := directoryPage[moderation.StaffBlock]{Items: make([]moderation.StaffBlock, 0, limit)}
	err := s.Work(ctx, func(ctx context.Context, tx ModerationStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		account, err := lockModerationAccount(ctx, tx, actor, id, false)
		if err != nil {
			return err
		}
		binding, err := json.Marshal(struct {
			Roles  []RoleScope
			Target string
			Actor  value.ID
			User   value.ID
		}{actor.Roles, "user_blocks", actor.AccountID, id})
		if err != nil {
			return err
		}
		position, err := s.decodeDirectoryCursor(cursor, binding)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		result.Items, err = tx.Accounts().BlockPage(ctx, moderation.StaffBlockPageParams{
			ID:          id,
			Position:    position,
			GlobalScope: scope.global,
			Regions:     scope.regions,
			Limit:       limit + 1,
		})
		if err != nil {
			return err
		}
		if len(result.Items) > limit {
			result.Items = result.Items[:limit]
			next := s.encodeDirectoryCursor(result.Items[limit-1].ID, binding)
			result.NextCursor = &next
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: account.region,
			TargetType: "user", Action: "read_private", Reason: "Staff account block history read"})
	})
	return result, err
}

type ChangeModerationUserStatusInput struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func (s Moderation) UpdateAccountStatus(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	command ChangeModerationUserStatusInput,
	request Request,
	reason string,
) (moderationAccount, error) {
	var result moderationAccount
	err := s.Work(ctx, func(ctx context.Context, tx ModerationStore) error {
		// Share the global role lock with grant changes to preserve one active admin.
		if err := lockStaffRoleChanges(ctx, tx); err != nil {
			return err
		}
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "user"); err != nil {
			return err
		}
		result, err = lockModerationAccount(ctx, tx, actor, id, false)
		if err != nil {
			return err
		}
		if err = checkModerationStaffTarget(ctx, tx, actor, result, command.Status); err != nil {
			return err
		}
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil || replay.Valid {
			return err
		}
		if !moderation.AccountState(result.Status) || !moderation.AccountState(command.Status) {
			return staffTransitionDenied
		}
		if command.Status != result.Status {
			if command.Status == "suspended" {
				if err = s.suspendAccountCoordination(ctx, tx, actor, id); err != nil {
					return err
				}
			}
			if err = tx.AccountStatus().ChangeAccountStatus(ctx, identity.AccountStatusChange{
				AccountID: id, Status: command.Status, RegionID: result.region,
			}); err != nil {
				return err
			}
			result.Status = command.Status
		}
		return request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: result.region,
			TargetType: "user", Action: "change_status", Reason: reason})
	})
	return result, err
}

type WarnModerationUserInput struct {
	Key    string `json:"message_key"`
	Reason string `json:"reason"`
}

func (s Moderation) IssueWarning(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	request Request,
	command WarnModerationUserInput,
	reason string,
) (value.ID, *time.Time, error) {
	var notice value.ID
	var at *time.Time
	err := s.Work(ctx, func(ctx context.Context, tx ModerationStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		account, err := lockModerationAccount(ctx, tx, actor, id, false)
		if err != nil {
			return err
		}
		if account.Status != "active" {
			return staffTransitionDenied
		}
		notice, err = request.replay(ctx, tx, actor.AccountID)
		if err != nil {
			return err
		}
		if notice.Valid {
			at, err = tx.Accounts().FindNotice(ctx, notice, id)
			return err
		}
		insertNoticeData, err := tx.Accounts().InsertNotice(ctx, id, command.Key)
		notice = insertNoticeData.Notice
		at = insertNoticeData.At
		if err != nil {
			return err
		}
		return request.record(ctx, tx, notice, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: account.region,
			TargetType: "user", Action: "warn_account", Reason: reason})
	})
	return notice, at, err
}
