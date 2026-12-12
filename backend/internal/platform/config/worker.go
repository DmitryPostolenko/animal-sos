package config

import (
	"errors"
	"os"
	"strconv"
	"time"
)

func loadResponseThresholds() (ResponseThresholds, error) {
	var thresholds ResponseThresholds
	urgent, err := responseMinutes("URGENT_NO_RESPONSE_MINUTES", 15)
	if err != nil {
		return thresholds, err
	}
	standard, err := responseMinutes("STANDARD_NO_RESPONSE_MINUTES", 60)
	if err != nil {
		return thresholds, err
	}
	if urgent > standard {
		return thresholds, errors.New("urgent response threshold must not exceed the standard threshold")
	}
	thresholds.Urgent, thresholds.Standard = urgent, standard
	return thresholds, nil
}

func responseMinutes(name string, fallback time.Duration) (time.Duration, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback * time.Minute, nil
	}
	minutes, err := strconv.Atoi(raw)
	if err != nil || minutes < 1 || minutes > 1440 {
		return 0, errors.New(name + " must be an integer from 1 to 1440")
	}
	return time.Duration(minutes) * time.Minute, nil
}

func (cfg *Settings) workerSettings() error {
	thresholds, err := loadResponseThresholds()
	if err != nil {
		return err
	}
	cfg.ResponseThresholds = thresholds
	cfg.PushMode = os.Getenv("PUSH_MODE")
	switch cfg.PushMode {
	case "", "off":
		cfg.PushMode = "off"
	case "recording":
		if cfg.Environment != "dev" {
			return errors.New("recording push requires APP_ENV=dev")
		}
	case "fcm":
		cfg.FCMProject = os.Getenv("FCM_PROJECT_ID")
	default:
		return errors.New("PUSH_MODE must be off, recording or fcm")
	}
	switch os.Getenv("DELETION_CLEANUP_ENABLED") {
	case "", "true":
		cfg.DeletionEnabled = true
	case "false":
	default:
		return errors.New("DELETION_CLEANUP_ENABLED must be true or false")
	}
	switch os.Getenv("WORKER_DELIVERY_ENABLED") {
	case "", "true":
		cfg.DeliveryEnabled = true
	case "false":
	default:
		return errors.New("WORKER_DELIVERY_ENABLED must be true or false")
	}
	return nil
}
