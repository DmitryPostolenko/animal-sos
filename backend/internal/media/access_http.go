package media

import (
	"context"
	"io"
	"net/http"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/gin-gonic/gin"
)

func (s *Service) openMedia(c *gin.Context) {
	id, ok := mediaID(c)
	var acknowledged *bool
	rendition := "processed"
	if !ok || !readFields(c, map[string]any{"acknowledge_warning": &acknowledged, "rendition": &rendition}) ||
		acknowledged == nil || (rendition != "processed" && rendition != "preview") {
		fail(c, invalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	out, err := s.authorizeOpen(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id, rendition, *acknowledged)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func emptyBody(c *gin.Context) bool {
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, 1))
	return err == nil && len(data) == 0
}

func (s *Service) streamMedia(c *gin.Context) {
	id, ok := mediaID(c)
	if !ok || !emptyBody(c) {
		fail(c, invalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	credentials := identity.Bearer(c.Request.Header.Values("Authorization"))
	key, err := s.streamKey(ctx, credentials, id)
	if err != nil {
		fail(c, err)
		return
	}
	data, err := s.store.Read(ctx, key, derivativeLimit(key))
	if err != nil {
		fail(c, concealMissing(err))
		return
	}
	// Storage can be slow. Recheck the current grant before returning bytes
	// without holding the account or case locks through the storage read.
	currentKey, err := s.streamKey(ctx, credentials, id)
	if err != nil {
		fail(c, err)
		return
	}
	if currentKey != key {
		fail(c, missing)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "image/jpeg", data)
}

func (s *Service) deleteMedia(c *gin.Context) {
	id, ok := mediaID(c)
	if !ok || !emptyBody(c) {
		fail(c, invalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	err := s.remove(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
