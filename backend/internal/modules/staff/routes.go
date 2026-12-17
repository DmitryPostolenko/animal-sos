package staff

import "github.com/gin-gonic/gin"

func (m *Module) Register(api *gin.RouterGroup) { m.routes.Register(api) }
