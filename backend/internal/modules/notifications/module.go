// Package notifications composes the mobile Inbox and device use cases.
package notifications

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/query"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/transport/http"
)

type Dependencies struct {
	Devices command.Devices
	Inbox   command.Inbox
	Reader  query.Inbox
}

type Module struct{ handler transport.Handler }

func New(deps Dependencies) *Module {
	return &Module{handler: transport.Handler{
		Devices: deps.Devices, Inbox: deps.Inbox, Reader: deps.Reader,
	}}
}
