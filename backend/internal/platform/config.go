package platform

import (
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications"
)

type config struct {
	databaseURL        string
	workerReadyURL     string
	reportsEnabled     bool
	deliveryEnabled    bool
	deletionEnabled    bool
	pushMode           string
	fcmProject         string
	responseThresholds notifications.ResponseThresholds
	mediaMode          string
}

func loadConfig(service Service) (config, error) {
	if os.Getenv("APP_ENV") != "dev" {
		return config{}, errors.New("APP_ENV must be dev")
	}

	cfg := config{databaseURL: os.Getenv("DATABASE_URL")}
	if strings.TrimSpace(cfg.databaseURL) == "" {
		return config{}, errors.New("DATABASE_URL is required")
	}

	if service == API || service == MediaWorker {
		cfg.mediaMode = os.Getenv("MEDIA_STORAGE_MODE")
		switch cfg.mediaMode {
		case "", "off":
			cfg.mediaMode = "off"
		case "local", "r2":
		default:
			return config{}, errors.New("MEDIA_STORAGE_MODE must be off, local or r2")
		}
		if service == MediaWorker && cfg.mediaMode == "off" {
			return config{}, errors.New("media worker requires a private storage mode")
		}
	}

	if service == Worker {
		thresholds, err := loadResponseThresholds()
		if err != nil {
			return config{}, err
		}
		cfg.responseThresholds = thresholds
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
		switch os.Getenv("DELETION_CLEANUP_ENABLED") {
		case "", "true":
			cfg.deletionEnabled = true
		case "false":
		default:
			return config{}, errors.New("DELETION_CLEANUP_ENABLED must be true or false")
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

func loadResponseThresholds() (notifications.ResponseThresholds, error) {
	var thresholds notifications.ResponseThresholds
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
