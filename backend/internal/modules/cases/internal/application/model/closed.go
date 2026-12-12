package model

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ClosedCase struct {
	ID           value.ID  `json:"id"`
	Status       string    `json:"status"`
	ClosedAt     time.Time `json:"closed_at"`
	Outcome      *string   `json:"outcome"`
	CancelReason *string   `json:"cancel_reason"`
}
