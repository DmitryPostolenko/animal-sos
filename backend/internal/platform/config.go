package platform

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

type config struct {
	databaseURL     string
	workerReadyURL  string
	reportsEnabled  bool
	deliveryEnabled bool
	pushMode        string
	fcmProject      string
}

func loadConfig(service Service) (config, error) {
	if os.Getenv("APP_ENV") != "dev" {
		return config{}, errors.New("APP_ENV must be dev")
	}

	cfg := config{databaseURL: os.Getenv("DATABASE_URL")}
	if strings.TrimSpace(cfg.databaseURL) == "" {
		return config{}, errors.New("DATABASE_URL is required")
	}

	if service == Worker {
		cfg.pushMode = os.Getenv("PUSH_MODE")
		switch cfg.pushMode {
		case "", "off":
			cfg.pushMode = "off"
		case "recording":
		case "fcm":
			cfg.fcmProject = os.Getenv("FCM_PROJECT_ID")
		default:
			return config{}, errors.New("PUSH_MODE must be off, recording or fcm")
		}
		switch os.Getenv("WORKER_DELIVERY_ENABLED") {
		case "", "true":
			cfg.deliveryEnabled = true
		case "false":
		default:
			return config{}, errors.New("WORKER_DELIVERY_ENABLED must be true or false")
		}
	}
	if service == API {
		switch os.Getenv("REPORTS_ENABLED") {
		case "true":
			cfg.reportsEnabled = true
		case "", "false":
		default:
			return config{}, errors.New("REPORTS_ENABLED must be true or false")
		}
		cfg.workerReadyURL = os.Getenv("WORKER_READY_URL")
		endpoint, err := url.Parse(cfg.workerReadyURL)
		if err != nil || endpoint.Scheme != "http" || endpoint.Hostname() == "" ||
			endpoint.User != nil || endpoint.EscapedPath() != "/readyz" ||
			endpoint.ForceQuery || endpoint.RawQuery != "" || endpoint.Fragment != "" {
			return config{}, errors.New("WORKER_READY_URL must be an HTTP readiness endpoint")
		}
	}
	return cfg, nil
}
