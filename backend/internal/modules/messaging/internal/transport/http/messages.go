package transport

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application/query"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	Send    command.Send
	History query.History
}

var keyPattern = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")

func (s Handler) Register(api *gin.RouterGroup) {
	api.GET("/cases/:id/messages", s.listCaseMessages)
	api.POST("/cases/:id/messages", s.sendCaseMessage)
}

func readMessageCommand(c *gin.Context, caseID value.ID) (command.Input, string, bool) {
	keys := c.Request.Header.Values("Idempotency-Key")
	if len(keys) != 1 || !keyPattern.MatchString(keys[0]) {
		return command.Input{}, "", false
	}
	fields, ok := httpapi.ReadStrictStringObject(c, 32<<10, "assignment_id", "client_message_id", "plain_text")
	if !ok {
		return command.Input{}, "", false
	}
	in := command.Input{CaseID: caseID, AssignmentID: value.ParseID(fields["assignment_id"]), ClientMessageID: value.ParseID(fields["client_message_id"]), PlainText: fields["plain_text"]}
	key := keys[0]
	valid := in.AssignmentID.Valid && in.ClientMessageID.Valid &&
		validPrivateText(&in.PlainText, 2000) && strings.TrimSpace(in.PlainText) != ""
	return in, key, valid
}

func (s Handler) listCaseMessages(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery, "after_cursor")
	before, after := params.Get("cursor"), params.Get("after_cursor")
	if !id.Valid || !valid || (before != "" && after != "") || len(after) > maxCursorLength {
		writeCaseProblem(c, contract.ErrInvalidCursor)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	page, err := s.History.Participant(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id, before, after, limit)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

func (s Handler) sendCaseMessage(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, contract.ErrInvalidCursor)
		return
	}
	command, key, valid := readMessageCommand(c, id)
	if !valid {
		writeCaseProblem(c, contract.ErrInvalidCursor)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	message, err := s.Send.Execute(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), key, command)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, message)
}

func validPrivateText(text *string, maxLength int) bool {
	return text == nil || (utf8.RuneCountInString(*text) <= maxLength &&
		!strings.ContainsFunc(*text, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
		}))
}
