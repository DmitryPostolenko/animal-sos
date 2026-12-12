package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) listJobs(c *gin.Context) {
	listDirectory(s, c, "job", readJobPage, func(j jobSummary) pgtype.UUID { return j.ID })
}
