package transport

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s operationsHandler) listJobs(c *gin.Context) {
	result, err := s.ops.ListJobs(c.Request.Context(), s.credentials(c), c.Request.URL.RawQuery)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentPage(result))
}
