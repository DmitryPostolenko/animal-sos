package cases

import "github.com/gin-gonic/gin"

func (s *Handler) RegisterCases(api *gin.RouterGroup) {
	api.GET("/cases", s.listPublic)
	api.GET("/cases/possible-duplicates", s.listPossibleDuplicates)
	api.POST("/cases/:id/follow", s.followCase)
	api.DELETE("/cases/:id/follow", s.unfollowCase)
	api.POST("/cases/:id/observations", s.addObservation)
	api.POST("/cases/:id/claim", s.claimCase)
	api.POST("/cases/:id/release", s.releaseCase)
	api.POST("/cases", s.create)
	api.GET("/cases/:id", s.getDetail)
	api.GET("/cases/:id/events", s.listEvents)
	api.PATCH("/cases/:id", s.update)
	api.GET("/me/cases", s.listMine)
	api.GET("/responder/cases", s.listResponderCases)
	s.registerLifecycle(api)
}
