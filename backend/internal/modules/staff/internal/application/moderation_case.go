package application

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ModerateCaseInput struct {
	Action  string `json:"action"`
	Reason  string `json:"reason"`
	Version int64  `json:"version"`
}

func (s Moderation) ApplyVisibility(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	request Request,
	version int64,
	command ModerateCaseInput,
	reason string,
) (cases.StaffCaseDetail, error) {
	var result cases.StaffCaseDetail
	err := s.Work(ctx, func(ctx context.Context, tx ModerationStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "case"); err != nil {
			return err
		}
		records, err := lockStaffCases(ctx, tx, actor, true, id)
		if err != nil {
			return err
		}
		entry := records[id]
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil {
			return err
		}
		if !replay.Valid {
			if entry.Version != version {
				return staffCaseVersionConflict
			}
			err = tx.Visibility().Apply(ctx, cases.StaffVisibilityChange{Case: entry, Actor: actor.AccountID, Action: command.Action})
			if err == cases.ErrVisibilityNotAllowed {
				return staffTransitionDenied
			}
			if err != nil {
				return err
			}
			if err = request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id,
				RegionID: entry.RegionID, TargetType: "case", Action: "moderate", Reason: reason}); err != nil {
				return err
			}
		}
		if err = insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: entry.RegionID,
			TargetType: "case", Action: "read_private", Reason: "Staff case projection after moderation"}); err != nil {
			return err
		}
		result, err = readStaffCase(ctx, tx, id, scopeDirectory(actor.Roles))
		return err
	})
	return result, err
}
