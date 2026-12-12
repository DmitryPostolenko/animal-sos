package query

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
)

type ProfileReader interface {
	Profile(context.Context, []byte, time.Time) (*application.Profile, error)
}

type Profile struct {
	Reader ProfileReader
	Now    application.Clock
}

func (s Profile) Read(ctx context.Context, token string) (application.Profile, error) {
	if token == "" {
		return application.Profile{}, contract.ErrRequired
	}
	account, err := s.Reader.Profile(ctx, application.TokenDigest(token), s.Now())
	if err != nil {
		return application.Profile{}, err
	}
	if account == nil {
		return application.Profile{}, contract.ErrRequired
	}
	return *account, nil
}
