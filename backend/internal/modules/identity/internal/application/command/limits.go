package command

import (
	"context"
	"encoding/binary"
	"math"
	"slices"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type RateStore interface {
	LockScope(context.Context, int64) error
	WindowStart(context.Context, []byte, time.Time, int32) (time.Time, error)
	ResendAt(context.Context, []byte) (time.Time, error)
	AddEvent(context.Context, []byte, time.Time) error
}

type Limits struct {
	IPSendsPerHour, DeviceSendsPerHour                 int32
	IPVerificationsPerHour, DeviceVerificationsPerHour int32
}

type Proofs struct {
	Now    application.Clock
	Digest application.Digest
	Limits Limits
}

type scope struct {
	key    []byte
	limit  int32
	resend bool
}

func (s Proofs) verification(ctx context.Context, r RateStore, ip string, device value.ID) error {
	scopes := []scope{{key: s.Digest("verify-ip", []byte(ip)), limit: s.Limits.IPVerificationsPerHour}}
	if device.Valid {
		scopes = append(scopes, scope{key: s.Digest("verify-device", device.Bytes[:]), limit: s.Limits.DeviceVerificationsPerHour})
	}
	_, err := s.reserve(ctx, r, scopes)
	return err
}

func (s Proofs) sending(ctx context.Context, r RateStore, key []byte, ip string, device value.ID) (time.Time, error) {
	scopes := []scope{
		{key: key, limit: 5, resend: true},
		{key: s.Digest("send-ip", []byte(ip)), limit: s.Limits.IPSendsPerHour},
	}
	if device.Valid {
		scopes = append(scopes, scope{key: s.Digest("send-device", device.Bytes[:]), limit: s.Limits.DeviceSendsPerHour})
	}
	return s.reserve(ctx, r, scopes)
}

// Lock all scopes in the same order before checking the most restrictive window.
func (s Proofs) reserve(ctx context.Context, r RateStore, scopes []scope) (time.Time, error) {
	ids := make([]int64, 0, len(scopes))
	for _, item := range scopes {
		ids = append(ids, int64(binary.BigEndian.Uint64(item.key)))
	}
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if err := r.LockScope(ctx, id); err != nil {
			return time.Time{}, err
		}
	}
	at := s.Now()
	var retry time.Time
	for _, item := range scopes {
		event, err := r.WindowStart(ctx, item.key, at.Add(-time.Hour), item.limit-1)
		if err != nil {
			return time.Time{}, err
		}
		if !event.IsZero() && event.Add(time.Hour).After(retry) {
			retry = event.Add(time.Hour)
		}
		if item.resend {
			resend, err := r.ResendAt(ctx, item.key)
			if err != nil {
				return time.Time{}, err
			}
			if resend.After(retry) {
				retry = resend
			}
		}
	}
	if retry.After(at) {
		return time.Time{}, &contract.Failure{Code: "RATE_LIMITED", RetryAfter: int(math.Ceil(retry.Sub(at).Seconds()))}
	}
	for _, item := range scopes {
		if err := r.AddEvent(ctx, item.key, at); err != nil {
			return time.Time{}, err
		}
	}
	return at, nil
}
