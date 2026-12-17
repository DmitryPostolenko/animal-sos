package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s mediaHandler) registerMedia(routes *gin.RouterGroup) {
	routes.POST("/media/:id/access", s.requestMediaAccess)
	routes.GET("/media/:id/stream", s.streamMedia)
}

func (s mediaHandler) requestMediaAccess(c *gin.Context) {
	id := application.ParseID(c.Param("id"))
	var body requestMediaAccessInput
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 4096, []string{"rendition", "reason"}, []string{"acknowledge_warning"}, nil, &body) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	switch body.Rendition {
	case "processed":
		if body.Acknowledged != nil {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
	case "original":
		if body.Acknowledged == nil || !*body.Acknowledged {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
	default:
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	reason, valid := application.CleanDirectoryText(body.Reason, 500)
	if !valid {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	ctx := c.Request.Context()
	token := s.ops.Token()

	target, err := s.ops.GrantMediaAccess(ctx, s.credentials(c), id, application.RequestMediaAccessInput(body), token, reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"media_id": id, "rendition": body.Rendition, "stream_grant": token,
		"expires_at": target.ExpiresAt.UTC(), "content_type": target.ContentType})
}

func (s mediaHandler) streamMedia(c *gin.Context) {
	id := application.ParseID(c.Param("id"))
	tokens := c.Request.Header.Values("X-Staff-Media-Grant")
	if !id.Valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 ||
		len(tokens) != 1 || !tokenPattern.MatchString(tokens[0]) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	ctx := c.Request.Context()
	data, kind, err := s.ops.Stream(ctx, s.credentials(c), id, tokens[0])
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", "inline")
	c.Data(http.StatusOK, kind, data)
}
