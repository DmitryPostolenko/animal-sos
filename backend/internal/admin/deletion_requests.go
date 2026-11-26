package admin

import (
	"context"
	"errors"
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type deletionCommand struct {
	Confirm bool   `json:"confirm"`
	Reason  string `json:"reason"`
	Version int64  `json:"-"`
}

func (s *Service) requestDeletion(service *deletion.Service, target string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		id := readUUID(c.Param("id"))
		var command deletionCommand
		if !id.Valid || c.Request.URL.RawQuery != "" ||
			!readDirectoryObject(c, 8192, []string{"confirm", "reason"}, nil, nil, &command) ||
			!command.Confirm {
			writeStaffError(c, errInvalidInput)
			return
		}
		reason, valid := cleanDirectoryText(command.Reason, 500)
		if !valid {
			writeStaffError(c, errInvalidInput)
			return
		}
		command.Reason = reason
		operation := "delete_account"
		if target == "case" {
			version, err := cases.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
			if err != nil {
				writeStaffCaseError(c, err)
				return
			}
			command.Version = version
			operation = "delete_case"
		}
		request, err := s.newDirectoryRequest(c, operation, id, struct {
			Reason  string
			Version int64
		}{reason, command.Version})
		if err != nil {
			writeStaffError(c, err)
			return
		}

		var receipt deletion.Receipt
		err = s.tx(ctx, func(tx pgx.Tx) error {
			actor, err := s.fullStaff(c, tx, true)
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
			err = tx.QueryRow(ctx, `SELECT a.id FROM public.identity_accounts a WHERE a.id=$1
				AND (a.status IN ('active','suspended') OR EXISTS
				  (SELECT 1 FROM public.deletion_jobs j WHERE j.account_id=a.id)) FOR NO KEY UPDATE`, id).Scan(&account)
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
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		if target == "case" {
			c.Status(http.StatusNoContent)
			return
		}
		c.JSON(http.StatusAccepted, receipt)
	}
}

func verifyCaseDeletion(ctx context.Context, tx pgx.Tx, id pgtype.UUID, version int64, replay bool) (pgtype.UUID, error) {
	var region pgtype.UUID
	var current int64
	err := tx.QueryRow(ctx, "SELECT region_id,version FROM public.cases WHERE id=$1 FOR UPDATE", id).Scan(&region, &current)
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
