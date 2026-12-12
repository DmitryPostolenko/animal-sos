package cases

import (
	"io"
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
)

func (s *Handler) followCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	key, valid := readCaseKey(c)
	if !id.Valid || !valid || !emptyCaseCommand(c.Request) {
		writeCaseProblem(c, invalidInput)
		return
	}
	if _, err := s.writeFollowUp(c.Request.Context(), identity.CredentialsFrom(c.Request), id, key, nil, false); err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Handler) unfollowCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || !emptyCaseCommand(c.Request) {
		writeCaseProblem(c, invalidInput)
		return
	}
	if _, err := s.writeFollowUp(c.Request.Context(), identity.CredentialsFrom(c.Request), id, "", nil, true); err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Handler) addObservation(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	raw, key, valid := readCaseCommand(c)
	if !id.Valid || !valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	observation, valid := parseObservation(raw)
	if !valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	result, err := s.writeFollowUp(c.Request.Context(), identity.CredentialsFrom(c.Request), id, key, &observation, false)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func emptyCaseCommand(request *http.Request) bool {
	if request.URL.RawQuery != "" || request.ContentLength > 0 {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, 1))
	return err == nil && len(body) == 0
}
