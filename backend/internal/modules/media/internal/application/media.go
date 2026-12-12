package application

import (
	"context"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Derivative struct {
	State, Processed, Preview string
	Assignment                value.ID
	Warning, Stream           bool
}

func (m Derivative) Key(rendition string) (string, error) {
	key := m.Processed
	if rendition == "preview" {
		key = m.Preview
	}
	if domain.DerivativeLimit(key) == 0 || !strings.HasPrefix(key, rendition+"/") {
		return "", ErrMissing
	}
	return key, nil
}

type Resolver interface {
	Session
	Resolve(ctx context.Context, actor, id value.ID) (Derivative, error)
}
