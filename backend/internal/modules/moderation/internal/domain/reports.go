package domain

import (
	"errors"
	"slices"
)

func ValidReport(target, reason string) bool {
	return slices.Contains([]string{"case", "media", "message", "user"}, target) &&
		slices.Contains([]string{"shock_content", "unrelated_content", "violence_or_threats", "personal_data", "spam_or_fraud", "incorrect_information", "other"}, reason)
}

var (
	ErrConflict = errors.New("TRANSITION_NOT_ALLOWED")
	ErrReused   = errors.New("IDEMPOTENCY_KEY_REUSED")
	ErrLimited  = errors.New("RATE_LIMITED")
)
