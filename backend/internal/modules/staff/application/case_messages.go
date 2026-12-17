package application

import (
	"context"
	"encoding/json"
	"errors"

	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	cursorfmt "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application/cursor"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffCaseMessagesRequest struct {
	Reason      string
	AfterCursor *string
	Limit       int
}

func (s Casework) CaseMessages(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	reason string,
	afterCursor string,
	request StaffCaseMessagesRequest,
) (messaging.Page, error) {
	var result messaging.Page
	err := s.Work(ctx, func(ctx context.Context, tx CaseworkStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		records, err := lockStaffCases(ctx, tx, actor, false, id)
		if err != nil {
			return err
		}
		region := records[id].RegionID
		binding, err := json.Marshal(struct {
			Actor  value.ID
			Roles  []cursorfmt.Role
			Region value.ID
			Reason string
		}{Actor: actor.AccountID, Roles: cursorRoles(actor.Roles), Region: region, Reason: reason})
		if err != nil {
			return err
		}
		result, err = tx.Messages()(ctx, string(binding), id, afterCursor, request.Limit)
		if errors.Is(err, messaging.ErrInvalidCursor) {
			return ErrInvalidInput
		}
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: actor.AccountID, TargetID: id, RegionID: region,
			Action: "read_private", TargetType: "case", Reason: reason,
		})
	})
	return result, err
}
