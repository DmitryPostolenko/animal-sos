package postgres

import (
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	mediacontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RegisterMobileMedia mounts private attachments for Rescue when storage is configured.
// Staff and Erasure bind their own operations on their existing transactions.
func RegisterMobileMedia(routes *gin.RouterGroup, pool *pgxpool.Pool, auth func(pgx.Tx) identity.Access, objects mediacontract.ObjectStore, key [32]byte, enabled bool) {
	media.New(pool, auth, objects, key, enabled).Register(routes)
}
