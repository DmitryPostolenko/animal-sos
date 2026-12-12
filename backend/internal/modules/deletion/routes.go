package deletion

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/application"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/transport/http"
	"github.com/gin-gonic/gin"
)

func (s *Service) Register(api *gin.RouterGroup, auth Proofs) {
	transport.Register(api, auth.Start, application.Confirmation{Work: s.unit.Confirmation(auth.Bind, s.Bind)})
}
