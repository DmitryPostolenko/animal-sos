package cases

import (
	"context"
	"net/http"
	"strings"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Handler) RegisterMessages(api *gin.RouterGroup) {
	api.GET("/cases/:id/messages", s.listCaseMessages)
	api.POST("/cases/:id/messages", s.sendCaseMessage)
}

func readMessageCommand(c *gin.Context, caseID pgtype.UUID) (messageCommand, string, bool) {
	raw, key, ok := readCaseCommand(c)
	if !ok {
		return messageCommand{}, "", false
	}
	var command messageCommand
	var assignment, clientID string
	if !decodeCreateObject(raw, map[string]createField{
		"assignment_id":     {target: &assignment},
		"client_message_id": {target: &clientID},
		"plain_text":        {target: &command.PlainText},
	}) {
		return messageCommand{}, "", false
	}
	command.CaseID = caseID
	command.AssignmentID = caseUUID(assignment)
	command.ClientMessageID = caseUUID(clientID)
	valid := command.AssignmentID.Valid && command.ClientMessageID.Valid &&
		validPrivateText(&command.PlainText, 2000) && strings.TrimSpace(command.PlainText) != ""
	return command, key, valid
}

func (s *Handler) listCaseMessages(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery, "after_cursor")
	before, after := params.Get("cursor"), params.Get("after_cursor")
	if !id.Valid || !valid || (before != "" && after != "") || len(after) > maxCursorLength {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, true, s.messageQuery(id, before, after, limit))
}

func (s *Handler) sendCaseMessage(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	command, key, valid := readMessageCommand(c, id)
	if !valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	message, err := s.commitMessage(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), key, command)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, message)
}
