package responders

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
	"github.com/gin-gonic/gin"
)

func (s *Service) Register(api *gin.RouterGroup) {
	api.POST("/responders/application", s.apply)
	api.POST("/me/pilot-onboarding", s.onboard)
	api.GET("/me/responder-profile", s.getProfile)
	api.PATCH("/me/responder-profile", s.patchProfile)
}

func (s *Service) apply(c *gin.Context) {
	raw, key, ok := readCommand(c)
	command, valid := readApplication(raw)
	if !ok || !valid {
		writeProblem(c, invalidInput)
		return
	}
	s.profile(c, http.StatusCreated, s.replayable("apply", key, command, command.apply))
}

func (s *Service) getProfile(c *gin.Context) {
	if c.Request.URL.RawQuery != "" {
		writeProblem(c, invalidInput)
		return
	}
	s.profile(c, http.StatusOK, nil)
}

func (s *Service) patchProfile(c *gin.Context) {
	raw, key, ok := readCommand(c)
	command, valid := readPatch(raw)
	if !ok || !valid {
		writeProblem(c, invalidInput)
		return
	}
	s.profile(c, http.StatusOK, s.replayable("update_profile", key, command, command.apply))
}

func (s *Service) profile(c *gin.Context, status int, action operation) {
	c.Header("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.runProfile(ctx, identity.CredentialsFrom(c.Request), action)
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.JSON(status, result)
}

func writeProblem(c *gin.Context, err error) {
	c.Header("Cache-Control", "private, no-store")
	p, retryAfter := profileFailure(err)
	if retryAfter != nil {
		c.Header("Retry-After", strconv.Itoa(*retryAfter))
	}
	c.JSON(p.status, gin.H{"error": gin.H{
		"code": p.code, "message_key": "errors." + strings.ToLower(p.code),
		"request_id": requestmeta.ID(c), "field_errors": []any{}, "retry_after_seconds": retryAfter,
	}})
}
