package notifications

import (
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/infrastructure/cryptoimpl"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/infrastructure/cursor"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/infrastructure/postgres"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/transport/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DeviceTokenCodec = cryptoimpl.DeviceTokenCodec

func NewDeviceTokenCodec(key [32]byte) (*DeviceTokenCodec, error) {
	return cryptoimpl.NewDeviceTokenCodec(key)
}

type Module struct{ handler transport.Handler }

func New(pool *pgxpool.Pool, auth func(pgx.Tx) identity.Access, key [32]byte, tokens *DeviceTokenCodec) (*Module, error) {
	codec, err := cursor.New(key)
	if err != nil {
		return nil, err
	}
	if tokens == nil {
		return nil, application.ErrUnavailable
	}
	return &Module{handler: transport.Handler{
		Devices: command.Devices{Seal: tokens.Seal, Work: postgres.Work(pool, auth, func(s postgres.Store) command.DeviceStore { return s })},
		Inbox:   command.Inbox{Work: postgres.Work(pool, auth, func(s postgres.Store) command.InboxStore { return s })},
		Reader:  query.Inbox{Cursor: codec, Work: postgres.Work(pool, auth, func(s postgres.Store) query.Reader { return s })},
	}}, nil
}
