package messaging

import (
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/infrastructure/cursor"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/infrastructure/postgres"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/transport/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	handler transport.Handler
	staff   cursor.Codec
}

type Dependencies struct {
	Account func(pgx.Tx) identity.ActiveAccount
	Lock    func(pgx.Tx) cases.LockForMessage
}

type Config struct {
	Enabled       bool
	Key, StaffKey [32]byte
}

func New(pool *pgxpool.Pool, deps Dependencies, cfg Config) (*Module, error) {
	mobile, err := cursor.New(cfg.Key)
	if err != nil {
		return nil, err
	}
	staff, err := cursor.New(cfg.StaffKey)
	if err != nil {
		return nil, err
	}
	reads := postgres.Work(pool, deps.Account, nil, func(s postgres.Store) query.Store { return s })
	writes := postgres.Work(pool, deps.Account, deps.Lock, func(s postgres.Store) command.Store { return s })
	return &Module{staff: staff, handler: transport.Handler{
		Send:    command.Send{Key: cfg.Key, Work: writes, Enabled: cfg.Enabled},
		History: query.History{Cursor: mobile, Work: reads},
	}}, nil
}

func (m *Module) Staff(tx pgx.Tx) contract.StaffHistory {
	return query.Staff{Reader: postgres.History(tx), Cursor: m.staff}.Read
}
