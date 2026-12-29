// Package postgres binds Rescue conversations to PostgreSQL work units.
package postgres

import (
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	adapter "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/infrastructure/postgres"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only registration and the caller-bound Staff reads cross this boundary.
type Module struct{ chat *messaging.Module }

type Dependencies struct {
	Account func(pgx.Tx) identity.ActiveAccount
	Lock    func(pgx.Tx) cases.LockForMessage
}

type Config struct {
	Enabled       bool
	Key, StaffKey [32]byte
}

func New(pool *pgxpool.Pool, deps Dependencies, cfg Config) (*Module, error) {
	chat, err := messaging.New(messaging.Dependencies{
		Reads:  adapter.Work(pool, deps.Account, nil, func(s adapter.Store) query.Store { return s }),
		Writes: adapter.Work(pool, deps.Account, deps.Lock, func(s adapter.Store) command.Store { return s }),
	}, cfg.Enabled, cfg.Key, cfg.StaffKey)
	if err != nil {
		return nil, err
	}
	return &Module{chat: chat}, nil
}

func (m *Module) Register(api *gin.RouterGroup) { m.chat.Register(api) }

func (m *Module) Staff(tx pgx.Tx) contract.StaffHistory {
	return m.chat.StaffHistory(adapter.History(tx))
}

func (m *Module) ReportMessage(tx pgx.Tx) contract.StaffReportMessage {
	return adapter.ReportMessage(tx)
}
