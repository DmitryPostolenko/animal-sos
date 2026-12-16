// Package moderation composes the Moderation capability over its application work unit.
package moderation

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/application"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/transport/http"
	"github.com/gin-gonic/gin"
)

type Module struct{ reports transport.Service }

func New(reports application.Reports) *Module {
	return &Module{reports: transport.Service{Reports: reports}}
}

func (m *Module) Register(api *gin.RouterGroup) { m.reports.Register(api) }
