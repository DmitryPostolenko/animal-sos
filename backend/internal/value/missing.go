package value

import (
	"errors"
)

// ErrMissing indicates an absent scoped record. Callers decide which denial is safe to expose.
var ErrMissing = errors.New("record not found")
