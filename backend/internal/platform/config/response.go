package config

import (
	"errors"
	"os"
	"strconv"
	"time"
)

type ResponseThresholds struct{ Urgent, Standard time.Duration }

func DefaultResponseThresholds() ResponseThresholds {
	return ResponseThresholds{Urgent: 15 * time.Minute, Standard: time.Hour}
}

func loadResponseThresholds() (ResponseThresholds, error) {
	defaults := DefaultResponseThresholds()
	urgent, err := responseMinutes("URGENT_NO_RESPONSE_MINUTES", defaults.Urgent)
	if err != nil {
		return ResponseThresholds{}, err
	}
	standard, err := responseMinutes("STANDARD_NO_RESPONSE_MINUTES", defaults.Standard)
	if err != nil {
		return ResponseThresholds{}, err
	}
	if urgent > standard {
		return ResponseThresholds{}, errors.New("urgent response threshold must not exceed the standard threshold")
	}
	return ResponseThresholds{Urgent: urgent, Standard: standard}, nil
}

func responseMinutes(name string, fallback time.Duration) (time.Duration, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	minutes, err := strconv.Atoi(raw)
	if err != nil || minutes < 1 || minutes > 1440 {
		return 0, errors.New(name + " must be an integer from 1 to 1440")
	}
	return time.Duration(minutes) * time.Minute, nil
}
