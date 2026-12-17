// Package deletion attaches the Erasure HTTP surface over existing proof and confirmation ports.
package deletion

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/application"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/transport/http"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/gin-gonic/gin"
)

func Register(api *gin.RouterGroup, start identity.StartDeletion, confirmation application.Confirmation) {
	transport.Register(api, start, confirmation)
}
