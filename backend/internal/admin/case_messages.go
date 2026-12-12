package admin

import (
	"context"
	"encoding/json"
	"errors"

	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type staffCaseMessagesRequest struct {
	Reason      string  `json:"reason"`
	AfterCursor *string `json:"after_cursor"`
	Limit       int     `json:"limit"`
}

func (s *Service) caseMessages(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	reason string,
	afterCursor string,
	request staffCaseMessagesRequest,
) (messaging.Page, error) {
	var result messaging.Page
	err := s.tx(ctx, func(tx pgx.Tx) error {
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
			Actor  pgtype.UUID
			Roles  []roleScope
			Region pgtype.UUID
			Reason string
		}{Actor: actor.AccountID, Roles: actor.Roles, Region: region, Reason: reason})
		if err != nil {
			return err
		}
		result, err = s.messages(tx)(ctx, string(binding), value.ID(id), afterCursor, request.Limit)
		if errors.Is(err, messaging.ErrInvalidCursor) {
			return errInvalidInput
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
