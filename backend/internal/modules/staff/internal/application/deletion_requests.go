package application

import (
	"context"
	"errors"

	erasure "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type DeletionCommand struct {
	Confirm bool   `json:"confirm"`
	Reason  string `json:"reason"`
	Version int64  `json:"-"`
}

func verifyCaseDeletion(ctx context.Context, tx DeletionStore, id value.ID, version int64, replay bool) (value.ID, error) {
	var region value.ID
	var current int64
	lockDeletionCaseData, err := tx.Requests().LockDeletionCase(ctx, id)
	region = lockDeletionCaseData.Region
	current = lockDeletionCaseData.Current
	if errors.Is(err, value.ErrMissing) {
		return region, ErrStaffNotFound
	}
	if err != nil || replay {
		return region, err
	}
	if current != version {
		return region, staffCaseVersionConflict
	}
	return region, nil
}

func deletionAudit(actor, id, region value.ID, target, reason string) auditEntry {
	return auditEntry{ActorID: actor, TargetID: id, RegionID: region,
		TargetType: target, Action: "request_deletion", Reason: reason}
}

func (s Deletion) SubmitDeletion(
	ctx context.Context,
	credentials Credentials,
	target string,
	request Request,
	id value.ID,
	command DeletionCommand,
) (erasure.Receipt, error) {
	var receipt erasure.Receipt
	reason, valid := CleanDirectoryText(command.Reason, 500)
	if !command.Confirm || !valid || !id.Valid || (target != "case" && target != "user") {
		return receipt, ErrInvalidInput
	}
	err := s.Work(ctx, func(ctx context.Context, tx DeletionStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if !hasGlobalStaffRole(actor.Roles) {
			return denyDirectory(ctx, tx, actor, target, "Global administrator required for deletion", errAccessDenied)
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, target); err != nil {
			return err
		}
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil {
			return err
		}
		if target == "case" {
			region, err := verifyCaseDeletion(ctx, tx, id, command.Version, replay.Valid)
			if err != nil || replay.Valid {
				return err
			}
			if err = request.record(ctx, tx, id, deletionAudit(actor.AccountID, id, region, target, reason)); err != nil {
				return err
			}
			return tx.Erase().StartCase(ctx, id, actor.AccountID)
		}
		// Administrators have global account scope. Lock the existing target
		// before auditing so a missing or unavailable account leaves no receipt.
		account, err := tx.Requests().LockDeletionAccount(ctx, id)
		if errors.Is(err, value.ErrMissing) {
			return ErrStaffNotFound
		}
		if err != nil {
			return err
		}
		if !replay.Valid {
			if err = request.record(ctx, tx, id, deletionAudit(actor.AccountID, id, value.ID{}, target, reason)); err != nil {
				return err
			}
		}
		receipt, err = tx.Erase().StartAccount(ctx, account)
		return err
	})
	return receipt, err
}
