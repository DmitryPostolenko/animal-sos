// Package identity composes the mobile Identity surface over its typed operations.
package identity

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application/query"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/transport/http"
)

type Dependencies struct {
	Send    command.Send
	Verify  command.Verify
	Refresh command.Refresh
	Account command.Account
	Profile query.Profile
}

type Module struct{ handler transport.Handler }

func New(deps Dependencies) *Module {
	return &Module{handler: transport.Handler{
		Send: deps.Send.Mobile, Verify: deps.Verify.Execute, Refresh: deps.Refresh.Execute,
		Account: deps.Account, Profile: deps.Profile.Read,
	}}
}
