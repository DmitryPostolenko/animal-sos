package transport

import (
	"context"
	"io"
	"net/http"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/command"
	"github.com/gin-gonic/gin"
)

func (s Handler) openMedia(c *gin.Context) {
	id, ok := mediaID(c)
	var acknowledged *bool
	rendition := "processed"
	if !ok || !readFields(c, map[string]any{"acknowledge_warning": &acknowledged, "rendition": &rendition}) ||
		acknowledged == nil || (rendition != "processed" && rendition != "preview") {
		fail(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	out, err := s.Open.Execute(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id, rendition, *acknowledged)
	if err != nil {
		fail(c, err)
		return
	}
	var path string
	if out.Kind == "authorized_stream" {
		path = "/api/v1/media/" + id.String() + "/stream"
	}
	c.JSON(http.StatusOK, struct {
		command.Descriptor
		StreamPath string `json:"stream_path,omitempty"`
	}{Descriptor: out, StreamPath: path})
}

func emptyBody(c *gin.Context) bool {
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, 1))
	return err == nil && len(data) == 0
}

func (s Handler) streamMedia(c *gin.Context) {
	id, ok := mediaID(c)
	if !ok || !emptyBody(c) {
		fail(c, application.ErrInvalid)
		return
	}
	const streamTimeout = 8 * time.Second
	if !allowResponse(c, streamTimeout+30*time.Second) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), streamTimeout)
	defer cancel()
	credentials := identity.Bearer(c.Request.Header.Values("Authorization"))
	data, err := s.Stream.Read(ctx, credentials, id)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "image/jpeg", data)
}

func (s Handler) deleteMedia(c *gin.Context) {
	id, ok := mediaID(c)
	if !ok || !emptyBody(c) {
		fail(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	err := s.Remove.Execute(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
