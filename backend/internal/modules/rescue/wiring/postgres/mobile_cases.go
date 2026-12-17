package postgres

import (
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RegisterMobileCases assembles and mounts the existing mobile Cases group.
// Staff continues to bind the same scoped operations separately.
func RegisterMobileCases(routes *gin.RouterGroup, pool *pgxpool.Pool, account func(pgx.Tx) identity.ActiveAccount, coverage func(pgx.Tx) geo.Coverage, profileLock cases.ProfileLock, cfg cases.Config) error {
	module, err := cases.New(pool, cases.Dependencies{Account: account, Coverage: coverage, ProfileLock: profileLock}, cfg)
	if err != nil {
		return err
	}
	module.Register(routes)
	return nil
}
