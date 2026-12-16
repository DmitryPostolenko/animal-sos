// Package messaging composes Rescue conversations over caller-supplied work.
package messaging

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/infrastructure/cursor"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/transport/http"
)

type Module struct {
	handler transport.Handler
	staff   cursor.Codec
}

type Dependencies struct {
	Reads  application.Work[query.Store]
	Writes application.Work[command.Store]
}

func New(deps Dependencies, enabled bool, key, staffKey [32]byte) (*Module, error) {
	mobile, err := cursor.New(key)
	if err != nil {
		return nil, err
	}
	staff, err := cursor.New(staffKey)
	if err != nil {
		return nil, err
	}
	return &Module{staff: staff, handler: transport.Handler{
		Send:    command.Send{Key: key, Work: deps.Writes, Enabled: enabled},
		History: query.History{Cursor: mobile, Work: deps.Reads},
	}}, nil
}

// StaffHistory receives a reader bound to the caller's authorized transaction.
func (m *Module) StaffHistory(reader query.Reader) contract.StaffHistory {
	return query.Staff{Reader: reader, Cursor: m.staff}.Read
}
