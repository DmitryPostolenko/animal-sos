package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Erasure interface {
	RetireCaseMedia(context.Context, value.ID) error
}
