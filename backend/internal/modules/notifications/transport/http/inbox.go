package transport

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/query"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	Devices command.Devices
	Inbox   command.Inbox
	Reader  query.Inbox
}

func (s Handler) RegisterInbox(api *gin.RouterGroup) {
	api.GET("/notifications", s.listNotifications)
	api.GET("/notifications/:id", s.getNotification)
	api.POST("/notifications/:id/read", s.markNotificationRead)
	api.POST("/notifications/:id/reply", s.replyToNotification)
}

func (s Handler) listNotifications(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery)
	if !valid {
		writeProblem(c, application.ErrInvalid)
		return
	}
	raw := params.Get("cursor")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	credentials := identity.Bearer(c.Request.Header.Values("Authorization"))
	optIn := c.Request.Header.Values("X-Animal-SOS-Outreach")
	result, err := s.Reader.List(ctx, credentials, raw, limit, len(optIn) == 1 && optIn[0] == "true")
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, inboxPage(result))
}

func (s Handler) getNotification(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeProblem(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	credentials := identity.Bearer(c.Request.Header.Values("Authorization"))
	result, err := s.Reader.Detail(ctx, credentials, id, c.GetHeader("X-Animal-SOS-Include-Case-Status") == "true")
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, noticeResponse(result))
}

func (s Handler) markNotificationRead(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 {
		writeProblem(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	err := s.Inbox.MarkRead(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id)
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s Handler) replyToNotification(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	fields, ok := httpapi.ReadStrictStringObject(c, 4096, "reply")
	if !id.Valid || !ok || c.Request.URL.RawQuery != "" {
		writeProblem(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	err := s.Inbox.Reply(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id, fields["reply"])
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

const (
	DefaultPageSize = 30
	MaxPageSize     = 100
	maxCursorLength = 1024
)

func readPageQuery(raw string) (url.Values, int, bool) {
	params, err := url.ParseQuery(raw)
	if err != nil {
		return nil, 0, false
	}
	for name, values := range params {
		if (name != "cursor" && name != "limit") ||
			len(values) != 1 || values[0] == "" {
			return nil, 0, false
		}
	}
	limit := DefaultPageSize
	if params.Has("limit") {
		limit, err = strconv.Atoi(params.Get("limit"))
		if err != nil || limit < 1 || limit > MaxPageSize {
			return nil, 0, false
		}
	}
	if len(params.Get("cursor")) > maxCursorLength {
		return nil, 0, false
	}
	return params, limit, true
}
