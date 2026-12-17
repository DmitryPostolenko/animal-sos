package model

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ClosedCase struct {
	ID           value.ID
	Status       string
	ClosedAt     time.Time
	Outcome      *string
	CancelReason *string
}
