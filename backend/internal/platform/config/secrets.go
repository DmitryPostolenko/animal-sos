package config

import (
	"errors"
	"os"
	"strings"
)

// DatabaseURLFromEnv loads the connection secret for a selected deployment environment.
func DatabaseURLFromEnv() (string, error) {
	switch os.Getenv("APP_ENV") {
	case "dev", "staging", "prod":
		return requiredSetting("DATABASE_URL")
	default:
		return "", errors.New("APP_ENV must be dev, staging or prod")
	}
}

func requiredSetting(name string) (string, error) {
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
