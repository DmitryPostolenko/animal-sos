// Package postgres assembles Participants over the existing database.
package postgres

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	delivery "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	responders "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewResponderProfiles binds one existing module for mobile registration
// and Staff reviews. The Staff binder joins its caller's transaction.
func NewResponderProfiles(pool *pgxpool.Pool, account func(pgx.Tx) identity.ActiveAccount, area func(pgx.Tx) geo.AreaCheck,
	revoke func(pgx.Tx) cases.StaffOperations, notice func(pgx.Tx) delivery.RecordResponderDecision, key [32]byte,
) (*responders.Module, func(*gin.RouterGroup)) {
	module := responders.New(pool, responders.Dependencies{Account: account, Area: area, Cases: revoke, Notices: notice}, key)
	return module, module.Register
}

// LockResponderProfile joins the mobile claim transaction. Rescue still decides
// case-specific eligibility once its pair, case and region locks are held.
func LockResponderProfile(ctx context.Context, tx pgx.Tx, actor value.ID) error {
	return responders.LockForCaseClaim(ctx, tx, actor)
}
