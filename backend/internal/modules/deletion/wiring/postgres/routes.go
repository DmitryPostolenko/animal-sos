package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/application"
	"github.com/gin-gonic/gin"
)

func (s *Service) Register(api *gin.RouterGroup, auth Proofs) {
	deletion.Register(api, auth.Start, application.Confirmation{Work: s.unit.Confirmation(auth.Bind, s.Bind)})
}
