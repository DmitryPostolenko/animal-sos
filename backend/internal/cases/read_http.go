package cases

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
)

func (s *Handler) readRequest(c *gin.Context, requiredAuth bool, read authorizedRead) {
	c.Header("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.readAuthorized(ctx, identity.CredentialsFrom(c.Request), requiredAuth, read)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Handler) getDetail(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, false, s.detailQuery(id))
}

func (s *Handler) listMine(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery, "scope")
	scope := params.Get("scope")
	if !valid || (scope != "reported" && scope != "accepted") {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, true, s.ownCasesQuery(scope, params.Get("cursor"), limit))
}

func (s *Handler) listEvents(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery)
	if !valid || !id.Valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, false, s.eventsQuery(id, params.Get("cursor"), limit))
}
