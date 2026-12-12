package transport

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type ReadCases interface {
	Detail(context.Context, identity.Credentials, value.ID) (model.Detail, error)
	List(context.Context, identity.Credentials, string, string, int) (query.ScopedPage, error)
	Events(context.Context, identity.Credentials, value.ID, string, int) (query.EventPage, error)
	Duplicates(context.Context, identity.Credentials, query.DuplicateFilter, int, string) (model.Page[model.PublicCase], error)
}

type Reader struct {
	Cases  ReadCases
	Search func(context.Context, query.Filter, int, string) (model.Page[model.PublicCase], error)
}

type Editor struct {
	Publish func(context.Context, identity.Credentials, command.Create, string) (model.ParticipantCase, error)
	Edit    func(context.Context, identity.Credentials, command.Expected, value.ID, command.Patch, string) (model.ParticipantCase, error)
}

type Coordination struct {
	Assignment func(context.Context, identity.Credentials, command.Expected, string, string, command.AssignmentInput) (model.Detail, error)
	Lifecycle  func(context.Context, identity.Credentials, command.Expected, string, string, command.LifecycleInput) (model.LifecycleResult, error)
}

type Participation struct {
	Follow func(context.Context, identity.Credentials, value.ID, string, *command.Observation, bool) (command.WitnessReceipt, error)
	Block  func(context.Context, identity.Credentials, string, string, value.ID) (command.BlockResult, error)
}

func Register(api *gin.RouterGroup, read Reader, write Editor, coord Coordination, participate Participation) {
	routes := api.Group("", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	routes.GET("/cases", read.listPublic)
	routes.GET("/cases/possible-duplicates", read.listPossibleDuplicates)
	routes.POST("/cases/:id/follow", participate.followCase)
	routes.DELETE("/cases/:id/follow", participate.unfollowCase)
	routes.POST("/cases/:id/observations", participate.addObservation)
	routes.POST("/cases/:id/claim", coord.claimCase)
	routes.POST("/cases/:id/release", coord.releaseCase)
	routes.POST("/cases", write.create)
	routes.GET("/cases/:id", read.getDetail)
	routes.GET("/cases/:id/events", read.listEvents)
	routes.PATCH("/cases/:id", write.update)
	routes.GET("/me/cases", read.listMine)
	routes.GET("/responder/cases", read.listResponderCases)
	coord.registerLifecycle(routes)
	participate.registerBlocks(routes)
}
