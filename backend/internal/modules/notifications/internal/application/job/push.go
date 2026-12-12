package job

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type PushLease struct {
	ID, Token value.ID
	Status    string
	Attempts  int32
	Expires   time.Time
}

type Target struct {
	Account, Device, Notice, Case value.ID
	Cipher                        []byte
	Type, Locale                  string
}

type PushQueue interface {
	ClaimPush(ctx context.Context, maxAttempts, seconds int32) (*PushLease, error)
	Target(context.Context, PushLease) (*Target, error)
	CompletePush(ctx context.Context, item PushLease, outcome, code string, delay time.Duration) error
}

type Push struct {
	Queue    PushQueue
	Provider application.PushProvider
	Open     func(value.ID, value.ID, []byte) (string, error)
}

// Next claims only one item. Provider I/O runs after the claim commits.
func (s Push) Next(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	item, err := s.Queue.ClaimPush(ctx, maxAttempts, leaseSeconds)
	if err != nil || item == nil {
		return false, err
	}
	if item.Status != "leased" {
		return true, nil
	}
	target, err := s.Queue.Target(ctx, *item)
	if err != nil {
		return true, err
	}
	result := domain.PushResult{Code: "STALE_TARGET"}
	if target != nil {
		token, tokenErr := s.Open(target.Account, target.Device, target.Cipher)
		message := domain.PushMessage{NotificationID: target.Notice.String(), Type: target.Type, Locale: target.Locale, ExpiresAt: item.Expires}
		if target.Case.Valid {
			message.CaseID = target.Case.String()
		}
		result = application.Deliver(ctx, s.Provider, message, token, tokenErr)
	}
	outcome, code, delay := domain.PushOutcome(item.ID.Bytes, item.Attempts, result)
	return true, s.Queue.CompletePush(ctx, *item, outcome, code, delay)
}
