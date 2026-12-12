package cases

import "github.com/gin-gonic/gin"

func (s *Handler) listPossibleDuplicates(c *gin.Context) {
	s.readRequest(c, false, s.duplicateQuery(c.Request.URL.RawQuery))
}
