package platform

import (
	"errors"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications"
)

type config struct {
	environment        string
	trustedProxyIPs    []string
	mailer             identity.CodeMailer
	databaseURL        string
	apiPoolCap         int32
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
	databaseURL, err := DatabaseURLFromEnv()
	if err != nil {
		return config{}, err
	}
	cfg := config{environment: os.Getenv("APP_ENV"), databaseURL: databaseURL}

	if service == API || service == MediaWorker {
		cfg.mediaMode = os.Getenv("MEDIA_STORAGE_MODE")
		switch cfg.mediaMode {
		case "", "off":
			cfg.mediaMode = "off"
		case "local":
			if cfg.environment != "dev" {
				return config{}, errors.New("local media storage requires APP_ENV=dev")
			}
		case "r2":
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
			if cfg.environment != "dev" {
				return config{}, errors.New("recording push requires APP_ENV=dev")
			}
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
		cfg.mailer, err = loadCodeMailer(cfg.environment)
		if err != nil {
			return config{}, err
		}
		if raw := os.Getenv("TRUSTED_PROXY_IPS"); raw != "" {
			for address := range strings.SplitSeq(raw, ",") {
				ip, err := netip.ParseAddr(strings.TrimSpace(address))
				if err != nil || ip.Zone() != "" || ip.IsUnspecified() {
					return config{}, errors.New("TRUSTED_PROXY_IPS requires exact proxy IP addresses")
				}
				cfg.trustedProxyIPs = append(cfg.trustedProxyIPs, ip.String())
			}
		}
		switch os.Getenv("REPORTS_ENABLED") {
		case "true":
			cfg.reportsEnabled = true
		case "", "false":
		default:
			return config{}, errors.New("REPORTS_ENABLED must be true or false")
		}
		if value, ok := os.LookupEnv("API_DB_POOL_CAP"); ok {
			n, err := strconv.ParseInt(value, 10, 32)
			if err != nil || n < 1 {
				return config{}, errors.New("API_DB_POOL_CAP must be a positive integer")
			}
			cfg.apiPoolCap = int32(n)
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

// DatabaseURLFromEnv loads the connection secret for a selected deployment environment.
func DatabaseURLFromEnv() (string, error) {
	switch os.Getenv("APP_ENV") {
	case "dev", "staging", "prod":
		return readRequiredSetting("DATABASE_URL")
	default:
		return "", errors.New("APP_ENV must be dev, staging or prod")
	}
}

func readRequiredSetting(name string) (string, error) {
	raw := os.Getenv(name)
	path := os.Getenv(name + "_FILE")
	if raw != "" && path != "" {
		return "", errors.New(name + " must use one source")
	}
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", errors.New(name + " file could not be read")
		}
		raw = string(data)
	}
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New(name + " is required")
	}
	return value, nil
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
