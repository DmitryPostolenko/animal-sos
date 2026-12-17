package transport

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s deletionHandler) listDeletionJobs(c *gin.Context) {
	result, err := s.ops.ListDeletions(c.Request.Context(), s.credentials(c), c.Request.URL.RawQuery)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentPage(result))
}
