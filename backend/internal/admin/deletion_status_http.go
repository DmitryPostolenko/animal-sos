package admin

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) listDeletionJobs(c *gin.Context) {
	listDirectory(s, c, "deletion", readDeletionPage, func(job deletion.Status) pgtype.UUID { return job.ID })
}
