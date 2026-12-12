package query

import (
	"context"
	"errors"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Grants interface {
	application.Resolver
	Rendition(ctx context.Context, family, id, assignment value.ID) (string, error)
}

type Stream struct {
	Work    application.Work[Grants]
	Objects contract.Reader
}

func (s Stream) key(ctx context.Context, c identity.Credentials, id value.ID) (string, error) {
	var key string
	err := application.Authorized(ctx, s.Work, c, func(ctx context.Context, r Grants, user identity.Session) error {
		item, err := r.Resolve(ctx, user.Account, id)
		if err != nil {
			return err
		}
		if item.State != "ready" || !item.Stream {
			return application.ErrMissing
		}
		rendition, err := r.Rendition(ctx, user.Family, id, item.Assignment)
		if err != nil {
			return err
		}
		key, err = item.Key(rendition)
		return err
	})
	if err != nil {
		return "", err
	}
	return key, nil
}

// Recheck the session, assignment and moderation state after object I/O.
func (s Stream) Read(ctx context.Context, c identity.Credentials, id value.ID) ([]byte, error) {
	key, err := s.key(ctx, c, id)
	if err != nil {
		return nil, err
	}
	data, err := s.Objects.Read(ctx, key, domain.DerivativeLimit(key))
	if errors.Is(err, contract.ErrObjectMissing) {
		return nil, application.ErrMissing
	}
	if err != nil {
		return nil, err
	}
	current, err := s.key(ctx, c, id)
	if err != nil {
		return nil, err
	}
	if current != key {
		return nil, application.ErrMissing
	}
	return data, nil
}
