package notifications

import (
	"github.com/gin-gonic/gin"
)

func (m *Module) Register(routes *gin.RouterGroup) {
	m.handler.RegisterInbox(routes)
	m.handler.RegisterDevices(routes)
}
