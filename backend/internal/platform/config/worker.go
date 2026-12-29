package config

import (
	"errors"
	"os"
)

func (cfg *Settings) workerSettings() error {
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
