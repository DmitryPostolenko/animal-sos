// Package responders composes volunteer profiles over their existing work ports.
package responders

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application/query"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/transport/http"
)

type Dependencies struct {
	Reads  application.Work[application.Reader]
	Writes application.Work[command.Store]
}

type Module struct{ handler transport.Handler }

func New(deps Dependencies, key [32]byte) *Module {
	return &Module{handler: transport.Handler{
		Profiles: command.Profiles{Key: key, Work: deps.Writes},
		Lookup:   query.Profile{Work: deps.Reads},
	}}
}
