package config

import (
	"errors"
	"os"
	"strings"
)

func (cfg *Settings) geocodingSettings() error {
	switch os.Getenv("GEOCODING_ENABLED") {
	case "", "false":
		return nil
	case "true":
	default:
		return errors.New("GEOCODING_ENABLED must be true or false")
	}
	if os.Getenv("MAPTILER_GEOCODING_AUTHORIZED") != "true" {
		return errors.New("MAPTILER_GEOCODING_AUTHORIZED must confirm written proxy and use approval")
	}
	if os.Getenv("MAPTILER_GEOCODING_KEY") != "" {
		return errors.New("MAPTILER_GEOCODING_KEY must not be set inline")
	}
	if os.Getenv("MAPTILER_GEOCODING_KEY_FILE") == "" {
		return errors.New("MAPTILER_GEOCODING_KEY_FILE is required")
	}
	key, err := requiredSetting("MAPTILER_GEOCODING_KEY")
	if err != nil {
		return err
	}
	if len(key) > 256 || strings.ContainsAny(key, " \t\r\n") {
		return errors.New("MAPTILER_GEOCODING_KEY must be a single credential")
	}
	cfg.MapTilerGeocodingKey = key
	return nil
}
