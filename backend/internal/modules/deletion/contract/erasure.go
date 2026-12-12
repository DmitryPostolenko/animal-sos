package contract

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var ErrNotDeletable = errors.New("target is unavailable for deletion")

type Erasure interface {
	StartAccount(context.Context, value.ID) (Receipt, error)
	StartCase(context.Context, value.ID, value.ID) error
}

type Receipt struct {
	ID             value.ID  `json:"id"`
	Status         string    `json:"status"`
	RequestedAt    time.Time `json:"requested_at"`
	CleanupDueAt   time.Time `json:"cleanup_due_at"`
	ExceptionCodes []string  `json:"exception_codes"`
}

type Status struct {
	ID             value.ID   `json:"id"`
	State          string     `json:"status"`
	RequestedAt    *time.Time `json:"requested_at"`
	CleanupDueAt   *time.Time `json:"cleanup_due_at"`
	CompletedAt    *time.Time `json:"completed_at"`
	ExceptionCodes []string   `json:"exception_codes"`
}
