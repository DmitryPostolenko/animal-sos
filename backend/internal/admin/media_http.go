package admin

import (
	"errors"
	"net/http"

	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/gin-gonic/gin"
)

func (s *Service) registerMedia(routes *gin.RouterGroup, store media.Reader) {
	routes.POST("/media/:id/access", s.requestMediaAccess)
	routes.GET("/media/:id/stream", func(c *gin.Context) { s.streamMedia(c, store) })
}

func (s *Service) requestMediaAccess(c *gin.Context) {
	id := readUUID(c.Param("id"))
	var body requestMediaAccessInput
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 4096, []string{"rendition", "reason"}, []string{"acknowledge_warning"}, nil, &body) {
		writeStaffError(c, errInvalidInput)
		return
	}
	switch body.Rendition {
	case "processed":
		if body.Acknowledged != nil {
			writeStaffError(c, errInvalidInput)
			return
		}
	case "original":
		if body.Acknowledged == nil || !*body.Acknowledged {
			writeStaffError(c, errInvalidInput)
			return
		}
	default:
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(body.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	token := newStaffToken()

	target, err := s.grantMediaAccess(ctx, s.credentials(c), id, body, token, reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"media_id": id, "rendition": body.Rendition, "stream_grant": token,
		"expires_at": target.expiresAt.UTC(), "content_type": target.contentType})
}

func (s *Service) streamMedia(c *gin.Context, store media.Reader) {
	id := readUUID(c.Param("id"))
	tokens := c.Request.Header.Values("X-Staff-Media-Grant")
	if !id.Valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 ||
		len(tokens) != 1 || !tokenPattern.MatchString(tokens[0]) {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	digest := s.staffDigest("staff-media-grant", []byte(tokens[0]))

	rendition, reason, target, err := s.consumeMediaGrant(ctx, s.credentials(c), digest, id)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	data, err := store.Read(ctx, target.objectKey, target.byteLimit)
	if errors.Is(err, media.ErrObjectMissing) || (err == nil && (len(data) == 0 || (rendition == "original" && int64(len(data)) != target.byteLimit))) {
		writeStaffError(c, errStaffNotFound)
		return
	}
	if err != nil {
		writeStaffError(c, err)
		return
	}
	err = s.auditMediaStream(ctx, s.credentials(c), id, rendition, digest, target, reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", "inline")
	c.Data(http.StatusOK, target.contentType, data)
}
