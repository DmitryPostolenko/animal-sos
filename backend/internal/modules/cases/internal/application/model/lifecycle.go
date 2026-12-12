package model

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ReviewReceipt struct {
	ID        value.ID  `json:"id"`
	CaseID    value.ID  `json:"case_id"`
	Type      string    `json:"type"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"created_at"`
}

// LifecycleResult restricts a command to the current grant or a review receipt.
type LifecycleResult interface{ lifecycleResult() }

func (ParticipantCase) lifecycleResult() {}
func (ClosedCase) lifecycleResult()      {}
func (PublicCase) lifecycleResult()      {}
func (ReviewReceipt) lifecycleResult()   {}
