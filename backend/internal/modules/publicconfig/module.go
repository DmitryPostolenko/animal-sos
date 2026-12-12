package publicconfig

import (
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/publicconfig/internal/application/query"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/publicconfig/internal/transport/http"
	"github.com/gin-gonic/gin"
)

type Config = query.Config

func Register(routes gin.IRoutes, regions geo.EnabledRegions, cfg Config) {
	service := query.Service{Config: cfg, Regions: regions}
	transport.Register(routes, service.Load)
}
