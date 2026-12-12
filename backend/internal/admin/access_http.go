package admin

import "github.com/gin-gonic/gin"

func (s *Service) registerAccess(routes *gin.RouterGroup) {
	routes.GET("/audit", s.handleAudit)
	routes.POST("/staff/:user_id/roles", s.handleRoleChange("grant_role"))
	routes.DELETE("/staff/:user_id/roles/:role_id", s.handleRoleChange("revoke_role"))
}
