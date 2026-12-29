// Package config reads and validates settings for each backend process.
package config

import (
	"errors"
	"os"
)

type Role string

const (
	API         Role = "api"
	Worker      Role = "worker"
	MediaWorker Role = "media-worker"
)

type Settings struct {
	Access    Access
	Journal   Journal
	DeviceKey [32]byte
	Storage   Storage

	Environment          string
	TrustedProxyIPs      []string
	Mail                 Mail
	DatabaseURL          string
	APIPoolCap           int32
	WorkerReadyURL       string
	ReportsEnabled       bool
	MapTilerGeocodingKey string
	DeliveryEnabled      bool
	DeletionEnabled      bool
	PushMode             string
	FCMProject           string
	ResponseThresholds   ResponseThresholds
}

func Load(service Role) (Settings, error) {
	if os.Getenv("DELETION_RECOVERY_MODE") == "true" {
		return Settings{}, errors.New("serving is disabled during journal recovery")
	}
	switch service {
	case API, Worker, MediaWorker:
	default:
		return Settings{}, errors.New("unsupported process role")
	}
	cfg, err := loadBase(service)
	if err != nil {
		return Settings{}, err
	}
	if service == API || service == Worker {
		cfg.Journal, err = readJournal()
		if err != nil {
			return Settings{}, err
		}
	}
	if service == API || service == MediaWorker {
		cfg.Storage, err = readStorage(cfg.Storage.Mode)
		if err != nil {
			return Settings{}, err
		}
	}
	if service == API || (service == Worker && cfg.DeliveryEnabled && cfg.PushMode != "off") {
		cfg.DeviceKey, err = readKey("PUSH_DEVICE_KEY")
		if err != nil {
			return Settings{}, err
		}
	}
	if service == API {
		cfg.Access, err = readAccess(cfg.Environment, cfg.Storage.Mode != "off", cfg.DeviceKey)
		if err != nil {
			return Settings{}, err
		}
	}
	return cfg, nil
}

func loadBase(service Role) (Settings, error) {
	databaseURL, err := DatabaseURLFromEnv()
	if err != nil {
		return Settings{}, err
	}
	cfg := Settings{Environment: os.Getenv("APP_ENV"), DatabaseURL: databaseURL}

	if service == API || service == MediaWorker {
		if err := cfg.mediaSettings(service == MediaWorker); err != nil {
			return Settings{}, err
		}
	}
	if service == API || service == Worker {
		cfg.ResponseThresholds, err = loadResponseThresholds()
		if err != nil {
			return Settings{}, err
		}
	}
	switch service {
	case Worker:
		err = cfg.workerSettings()
	case API:
		err = cfg.apiSettings()
	}
	if err != nil {
		return Settings{}, err
	}

	return cfg, nil
}
