package admin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type moderationAccount struct {
	ID          pgtype.UUID        `json:"id"`
	Status      string             `json:"status"`
	DisplayName *string            `json:"display_name"`
	Locale      *string            `json:"locale"`
	CreatedAt   pgtype.Timestamptz `json:"created_at"`
	region      pgtype.UUID
}

func lockModerationAccount(ctx context.Context, tx pgx.Tx, actor staffPrincipal, id pgtype.UUID, operational bool) (moderationAccount, error) {
	var account moderationAccount
	err := postgres.LockModerationAccount(ctx, tx, id).
		Scan(&account.ID, &account.Status, &account.DisplayName, &account.Locale, &account.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account, denyDirectory(ctx, tx, actor, "user", "Account unavailable in current staff scope", errStaffNotFound)
	}
	if err != nil {
		return account, err
	}

	scope := scopeDirectory(actor.Roles)
	err = postgres.AccountRegion(ctx, tx, id, operational, scope.global, scope.regions).Scan(&account.region)
	if errors.Is(err, pgx.ErrNoRows) {
		if !operational && scope.global {
			return account, nil
		}
		return account, denyDirectory(ctx, tx, actor, "user", "Account unavailable in current staff scope", errStaffNotFound)
	}
	return account, err
}

type staffBlock struct {
	ID        pgtype.UUID        `json:"id"`
	Blocker   pgtype.UUID        `json:"blocker_id"`
	Blocked   pgtype.UUID        `json:"blocked_id"`
	CreatedAt pgtype.Timestamptz `json:"created_at"`
}

func checkModerationStaffTarget(ctx context.Context, tx pgx.Tx, actor staffPrincipal, account moderationAccount, next string) error {
	var staff, adminTarget, otherActiveAdmin bool
	err := postgres.CheckStaffGrants(ctx, tx, account.ID).
		Scan(&staff, &adminTarget, &otherActiveAdmin)
	if err != nil {
		return err
	}
	if staff && !hasGlobalStaffRole(actor.Roles) {
		return denyDirectory(ctx, tx, actor, "user", "Account status requires administrator authority", errAccessDenied)
	}
	if adminTarget && account.Status == "active" && next == "suspended" && !otherActiveAdmin {
		return errLastActiveAdmin
	}
	return nil
}

type moderationHandoff struct {
	ID       pgtype.UUID
	RegionID pgtype.UUID
	Version  int64
}

func (s *Service) suspendAccountCoordination(ctx context.Context, tx pgx.Tx, actor staffPrincipal, target pgtype.UUID) error {
	rows, err := postgres.CoordinatedCases(ctx, tx, target)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[moderationHandoff])
	if err != nil {
		return err
	}
	scope := scopeDirectory(actor.Roles)
	for _, item := range items {
		if !scope.allows(item.RegionID) {
			return denyDirectory(ctx, tx, actor, "user", "Active coordination outside staff scope", errAccessDenied)
		}
		if item.Version == maxStaffCaseVersion {
			return staffTransitionDenied
		}
	}
	q := sqlc.New(tx)
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		assignment, err := q.ReadActiveCaseAssignment(ctx, item.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if assignment.ID.Valid {
			if err := s.caseOps(tx).Revoke(ctx, value.ID(item.ID), value.ID(assignment.ID), value.ID(actor.AccountID), cases.ParticipantSuspended, at.Time); err != nil {
				return err
			}
		} else if err := q.QueueAssignmentHandoff(ctx, item.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) moderationAccountDetail(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
) (moderationAccount, error) {
	var result moderationAccount
	err := s.tx(ctx, func(tx pgx.Tx) error {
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

func (s *Service) moderationContact(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	reason string,
) (string, error) {
	var email string
	err := s.tx(ctx, func(tx pgx.Tx) error {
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
		err = postgres.ContactEmail(ctx, tx, id).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			return denyDirectory(ctx, tx, actor, "user", "Verified account contact unavailable", errStaffNotFound)
		}
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: account.region,
			TargetType: "user", Action: "read_private", Reason: reason})
	})
	return email, err
}

func (s *Service) moderationBlocks(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	cursor string,
	limit int,
) (directoryPage[staffBlock], error) {
	result := directoryPage[staffBlock]{Items: make([]staffBlock, 0, limit)}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		account, err := lockModerationAccount(ctx, tx, actor, id, false)
		if err != nil {
			return err
		}
		binding, err := json.Marshal(struct {
			Roles  []roleScope
			Target string
			Actor  pgtype.UUID
			User   pgtype.UUID
		}{actor.Roles, "user_blocks", actor.AccountID, id})
		if err != nil {
			return err
		}
		position, err := s.decodeDirectoryCursor(cursor, binding)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		rows, err := postgres.BlockPage(ctx, tx, postgres.BlockPageParams{
			ID:          id,
			Position:    position,
			GlobalScope: scope.global,
			Regions:     scope.regions,
			Limit:       limit + 1,
		})
		if err != nil {
			return err
		}
		result.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[staffBlock])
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

type changeModerationUserStatusInput struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func (s *Service) updateAccountStatus(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	command changeModerationUserStatusInput,
	request directoryRequest,
	reason string,
) (moderationAccount, error) {
	var result moderationAccount
	err := s.tx(ctx, func(tx pgx.Tx) error {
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
		if !slices.Contains([]string{"active", "suspended"}, result.Status) {
			return staffTransitionDenied
		}
		if command.Status != result.Status {
			if command.Status == "suspended" {
				if err = s.suspendAccountCoordination(ctx, tx, actor, id); err != nil {
					return err
				}
			}
			if _, err = postgres.ChangeUserStatus(ctx, tx, id, command.Status, result.region); err != nil {
				return err
			}
			result.Status = command.Status
		}
		return request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: result.region,
			TargetType: "user", Action: "change_status", Reason: reason})
	})
	return result, err
}

type warnModerationUserInput struct {
	Key    string `json:"message_key"`
	Reason string `json:"reason"`
}

func (s *Service) issueWarning(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	request directoryRequest,
	command warnModerationUserInput,
	reason string,
) (pgtype.UUID, pgtype.Timestamptz, error) {
	var notice pgtype.UUID
	var at pgtype.Timestamptz
	err := s.tx(ctx, func(tx pgx.Tx) error {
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
			return postgres.FindNotice(ctx, tx, notice, id).Scan(&at)
		}
		err = postgres.InsertNotice(ctx, tx, id, command.Key).Scan(&notice, &at)
		if err != nil {
			return err
		}
		return request.record(ctx, tx, notice, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: account.region,
			TargetType: "user", Action: "warn_account", Reason: reason})
	})
	return notice, at, err
}
