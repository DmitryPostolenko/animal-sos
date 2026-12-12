package domain

import (
	"encoding/binary"
	"time"
)

// PushMessage contains only fields approved for the provider; the device token
// is a separate target and is never retained by the recording transport.
type PushMessage struct {
	NotificationID, CaseID, Type, Locale string
	ExpiresAt                            time.Time
}

type PushResult struct {
	Code       string
	RetryAfter time.Duration
}

const MaxAttempts = 5

func RetryDelayMillis(id [16]byte, attempt int32) int32 {
	window := int32(1000) << (min(max(attempt, 1), 7) - 1)
	half := min(window, 60000) / 2
	seed := binary.BigEndian.Uint32(id[:4])
	return half + int32(seed%uint32(half+1))
}

func PushOutcome(id [16]byte, attempts int32, result PushResult) (string, string, time.Duration) {
	switch result.Code {
	case "ACCEPTED", "RECORDED":
		return "done", "", 0
	case "EXPIRED", "STALE_TARGET":
		return "superseded", result.Code, 0
	case "TRANSIENT", "THROTTLED", "PROVIDER_AUTH", "TOKEN_UNAVAILABLE":
		if attempts >= MaxAttempts {
			return "failed", result.Code, 0
		}
		base := 10 * time.Second
		if result.Code == "THROTTLED" {
			base = time.Minute
		}
		window := base << (min(max(attempts, 1), MaxAttempts) - 1)
		jitter := time.Duration(RetryDelayMillis(id, attempts)) * time.Millisecond
		return "pending", result.Code, max(window+jitter, result.RetryAfter)
	case "UNREGISTERED":
		return "failed", result.Code, 0
	default:
		// Adapter-supplied error descriptions are never persisted.
		return "failed", "PROVIDER_REJECTED", 0
	}
}
