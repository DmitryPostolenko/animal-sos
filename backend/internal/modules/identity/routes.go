package identity

import (
	"github.com/gin-gonic/gin"
)

func (m *Module) Register(routes *gin.RouterGroup) { m.handler.Register(routes) }
