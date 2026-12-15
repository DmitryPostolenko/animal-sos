package contract

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var ErrVisibilityNotAllowed = errors.New("case visibility transition denied")

// VisibilityPolicy decides the requested visibility without accessing the case store.
type VisibilityPolicy func(state, situation, action string) (visibility, moderation string, allowed bool)

type StaffVisibilityChange struct {
	Case   StaffLockedCase
	Actor  value.ID
	Action string
}

// CaseVisibility applies a change to a case locked in the caller's staff transaction.
type CaseVisibility interface {
	Apply(context.Context, StaffVisibilityChange) error
}
