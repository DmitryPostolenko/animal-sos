package responders

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/infrastructure/postgres"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/transport/http"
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
	handler transport.Handler
	deps    Dependencies
}

func New(pool *pgxpool.Pool, deps Dependencies, key [32]byte) *Module {
	return &Module{deps: deps, handler: transport.Handler{
		Profiles: command.Profiles{Key: key, Work: postgres.Work(pool, deps.Account, deps.Area, func(s postgres.Store) command.Store { return s })},
		Lookup:   query.Profile{Work: postgres.Work(pool, deps.Account, deps.Area, func(s postgres.Store) application.Reader { return s })},
	}}
}

// Bind joins the existing staff transaction, including the audit and receipt.
func (m *Module) Bind(tx pgx.Tx) contract.Verification {
	return command.Verification{
		Reviews: postgres.Reviews{Tx: tx},
		Area:    m.deps.Area(tx),
		Revoke:  m.deps.Cases(tx).RevokeIncompatible,
		Notice:  m.deps.Notices(tx),
	}
}

func Retention(pool *pgxpool.Pool) func(context.Context) error { return postgres.Retention(pool) }
