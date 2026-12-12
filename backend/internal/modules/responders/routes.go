package responders

import (
	"github.com/gin-gonic/gin"
)

func (m *Module) Register(api *gin.RouterGroup) { m.handler.Register(api) }
