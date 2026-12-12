package query

import (
	"context"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application"
)

type Profile struct {
	Work application.Work[application.Reader]
}

func (s Profile) Read(ctx context.Context, c identity.Credentials) (application.Profile, error) {
	return application.Execute(ctx, s.Work, c, nil)
}
