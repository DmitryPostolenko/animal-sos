package cases

import (
	"context"
	"net/http"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/gin-gonic/gin"
)

func (s *Handler) RegisterInbox(api *gin.RouterGroup) {
	api.GET("/notifications", s.listNotifications)
	api.GET("/notifications/:id", s.getNotification)
	api.POST("/notifications/:id/read", s.markNotificationRead)
}

func (s *Handler) listNotifications(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery)
	if !valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	raw := params.Get("cursor")
	s.readRequest(c, true, s.inboxQuery(raw, limit))
}

func (s *Handler) getNotification(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, true, s.notificationQuery(id, c.GetHeader("X-Animal-SOS-Include-Case-Status") == "true"))
}

func (s *Handler) markNotificationRead(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	err := s.markRead(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
