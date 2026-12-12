package application

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/domain"
)

//go:generate moq -out mock_provider_test.go . PushProvider

type PushProvider interface {
	Send(context.Context, string, domain.PushMessage) domain.PushResult
}

// Deliver receives only a current target. A slow token lookup can outlive its lease.
func Deliver(ctx context.Context, provider PushProvider, message domain.PushMessage, token string, tokenErr error) domain.PushResult {
	if tokenErr != nil {
		return domain.PushResult{Code: "TOKEN_UNAVAILABLE"}
	}
	if time.Until(message.ExpiresAt) < time.Second {
		return domain.PushResult{Code: "EXPIRED"}
	}
	return provider.Send(ctx, token, message)
}
