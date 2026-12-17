// Package postgres binds Responders to PostgreSQL work units.
package postgres

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Account func(pgx.Tx) identity.ActiveAccount
	Area    func(pgx.Tx) geo.AreaCheck
	Cases   func(pgx.Tx) cases.StaffOperations
	Notices func(pgx.Tx) notifications.RecordResponderDecision
}

type Module struct {
	profiles *responders.Module
	deps     Dependencies
}

func New(pool *pgxpool.Pool, deps Dependencies, key [32]byte) *Module {
	profiles := responders.New(responders.Dependencies{
		Writes: postgres.Work(pool, deps.Account, deps.Area, func(s postgres.Store) command.Store { return s }),
		Reads:  postgres.Work(pool, deps.Account, deps.Area, func(s postgres.Store) application.Reader { return s }),
	}, key)
	return &Module{profiles: profiles, deps: deps}
}

func (m *Module) Register(api *gin.RouterGroup) { m.profiles.Register(api) }

// Bind joins the existing staff transaction, including the audit and receipt.
func (m *Module) Bind(tx pgx.Tx) contract.Verification {
	return command.Verification{
		Reviews: postgres.Reviews{Tx: tx},
		Area:    m.deps.Area(tx),
		Revoke:  m.deps.Cases(tx).RevokeIncompatible,
		Notice:  m.deps.Notices(tx),
	}
}

func LockForCaseClaim(ctx context.Context, tx pgx.Tx, actor value.ID) error {
	return postgres.LockForCaseClaim(ctx, tx, actor)
}

func Retention(pool *pgxpool.Pool) func(context.Context) error { return postgres.Retention(pool) }
