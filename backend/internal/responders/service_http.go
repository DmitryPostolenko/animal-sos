package responders

import (
	"context"
	"net/http"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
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
	result, err := s.runProfile(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), action)
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.JSON(status, result)
}

func writeProblem(c *gin.Context, err error) {
	c.Header("Cache-Control", "private, no-store")
	p, retryAfter := profileFailure(err)
	httpapi.Problem(c, p.status, p.code, retryAfter)
}
