package admin

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/messaging"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type staffCaseMessagesRequest struct {
	Reason      string  `json:"reason"`
	AfterCursor *string `json:"after_cursor"`
	Limit       int     `json:"limit"`
}

func (s *Service) readStaffCaseMessages(c *gin.Context) {
	id := readUUID(c.Param("id"))
	request := staffCaseMessagesRequest{Limit: 30}
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"reason"}, []string{"after_cursor", "limit"}, nil, &request) {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, ok := cleanDirectoryText(request.Reason, 500)
	if !ok || request.Limit < 1 || request.Limit > 100 {
		writeStaffError(c, errInvalidInput)
		return
	}
	afterCursor := ""
	if request.AfterCursor != nil {
		afterCursor = *request.AfterCursor
		if len(afterCursor) == 0 || len(afterCursor) > 1024 {
			writeStaffError(c, errInvalidInput)
			return
		}
	}

	ctx := c.Request.Context()
	var result messaging.Page
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, true)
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
		result, err = messaging.ReadStaffPage(ctx, sqlc.New(tx), s.key, string(binding), id, afterCursor, request.Limit)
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
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
