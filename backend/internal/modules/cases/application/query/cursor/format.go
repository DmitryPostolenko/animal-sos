// Package cursor preserves the existing authenticated Case cursor encodings.
package cursor

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Position struct {
	ID        value.ID  `json:"id"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SearchPosition struct {
	ID        value.ID  `json:"id"`
	UpdatedAt time.Time `json:"updated_at"`
	DistanceM float64   `json:"distance_m,omitempty"`
}

type Distance struct {
	ID        value.ID `json:"id"`
	DistanceM float64  `json:"distance_m"`
}
