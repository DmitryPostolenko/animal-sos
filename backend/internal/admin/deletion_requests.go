package admin

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type deletionCommand struct {
	Confirm bool   `json:"confirm"`
	Reason  string `json:"reason"`
	Version int64  `json:"-"`
}

func verifyCaseDeletion(ctx context.Context, tx pgx.Tx, id pgtype.UUID, version int64, replay bool) (pgtype.UUID, error) {
	var region pgtype.UUID
	var current int64
	err := postgres.LockDeletionCase(ctx, tx, id).Scan(&region, &current)
	if errors.Is(err, pgx.ErrNoRows) {
		return region, errStaffNotFound
	}
	if err != nil || replay {
		return region, err
	}
	if current != version {
		return region, staffCaseVersionConflict
	}
	return region, nil
}

func deletionAudit(actor, id, region pgtype.UUID, target, reason string) auditEntry {
	return auditEntry{ActorID: actor, TargetID: id, RegionID: region,
		TargetType: target, Action: "request_deletion", Reason: reason}
}

func (s *Service) submitDeletion(
	ctx context.Context,
	credentials staffCredentials,
	target string,
	request directoryRequest,
	id pgtype.UUID,
	command deletionCommand,
	reason string,
	service *deletion.Service,
) (deletion.Receipt, error) {
	var receipt deletion.Receipt
	err := s.tx(ctx, func(tx pgx.Tx) error {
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
			return service.StartCaseTx(ctx, tx, id, actor.AccountID)
		}
		// Administrators have global account scope. Lock the existing target
		// before auditing so a missing or unavailable account leaves no receipt.
		var account pgtype.UUID
		err = postgres.LockDeletionAccount(ctx, tx, id).Scan(&account)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStaffNotFound
		}
		if err != nil {
			return err
		}
		if !replay.Valid {
			if err = request.record(ctx, tx, id, deletionAudit(actor.AccountID, id, pgtype.UUID{}, target, reason)); err != nil {
				return err
			}
		}
		receipt, err = service.StartAccountTx(ctx, tx, account)
		return err
	})
	return receipt, err
}
