package cases

import "github.com/gin-gonic/gin"

func (s *Handler) listResponderCases(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery, "scope")
	scope := params.Get("scope")
	if !valid || (scope != "eligible" && scope != "active") {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, true, s.responderQuery(scope, params.Get("cursor"), limit))
}
