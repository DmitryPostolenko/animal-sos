package model

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ReviewReceipt struct {
	ID        value.ID
	CaseID    value.ID
	Type      string
	State     string
	CreatedAt time.Time
}

// LifecycleResult restricts a command to the current grant or a review receipt.
type LifecycleResult interface{ lifecycleResult() }

func (ParticipantCase) lifecycleResult() {}
func (ClosedCase) lifecycleResult()      {}
func (PublicCase) lifecycleResult()      {}
func (ReviewReceipt) lifecycleResult()   {}
