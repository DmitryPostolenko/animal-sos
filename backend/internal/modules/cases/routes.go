package cases

import (
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/transport/http"
	"github.com/gin-gonic/gin"
)

func (m *Module) Register(api *gin.RouterGroup) {
	transport.Register(api, m.read, m.edit, m.coordination, m.participation)
}
