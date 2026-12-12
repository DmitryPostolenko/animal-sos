package responders

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Service) onboard(c *gin.Context) {
	raw, key, ok := readCommand(c)
	command, valid := readPilotOnboarding(raw)
	if !ok || !valid {
		writeProblem(c, invalidInput)
		return
	}
	s.profile(c, http.StatusOK, s.replayable("pilot_onboarding", key, command, command.apply))
}
