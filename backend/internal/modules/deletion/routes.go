package deletion

import (
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/transport/http"
	"github.com/gin-gonic/gin"
)

func (s *Service) Register(api *gin.RouterGroup, auth Proofs) {
	transport.Register(api, auth.Start, s.confirmation(auth))
}
