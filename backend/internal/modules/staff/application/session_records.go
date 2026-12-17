package application

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type LockPendingResult struct {
	ID              value.ID
	ExpiresAt       time.Time
	Attempts        int16
	EncryptedSecret []byte
	RecoveryDigests [][]byte
}

type LockSessionResult struct {
	ID          value.ID
	ExpiresAt   time.Time
	StepUpUntil *time.Time
}
