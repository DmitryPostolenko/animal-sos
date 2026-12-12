package config

import (
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Identity struct {
	OTPKey                     [32]byte
	ReplayKey                  [32]byte
	TermsVersion               string
	PrivacyVersion             string
	IPSendsPerHour             int32
	DeviceSendsPerHour         int32
	IPVerificationsPerHour     int32
	DeviceVerificationsPerHour int32
}

type Access struct {
	Identity                     Identity
	StaffKey, CaseKey, MediaKey  [32]byte
	StaffOrigin, UGCRulesVersion string
}

func readAccess(environment string, media bool, deviceKey [32]byte) (Access, error) {
	var cfg Access
	id, err := loadIdentityConfig()
	if err != nil {
		return Access{}, err
	}
	cfg.Identity = id
	cfg.StaffOrigin = os.Getenv("STAFF_ADMIN_ORIGIN")
	if !validStaffOrigin(cfg.StaffOrigin) || (environment != "dev" && !strings.HasPrefix(cfg.StaffOrigin, "https://")) {
		return Access{}, errors.New("STAFF_ADMIN_ORIGIN must be a valid admin origin")
	}
	cfg.UGCRulesVersion, err = readIdentityVersion("CASE_UGC_RULES_VERSION")
	if err != nil {
		return Access{}, err
	}
	seen := map[[32]byte]bool{id.OTPKey: true, id.ReplayKey: true}
	if seen[deviceKey] {
		return Access{}, errors.New("device token key must be distinct")
	}
	seen[deviceKey] = true
	for _, entry := range []struct {
		name    string
		dest    *[32]byte
		enabled bool
	}{
		{"STAFF_AUTH_KEY", &cfg.StaffKey, true},
		{"CASE_CREATE_KEY", &cfg.CaseKey, true},
		{"MEDIA_REQUEST_KEY", &cfg.MediaKey, media},
	} {
		if !entry.enabled {
			continue
		}
		key, err := readKey(entry.name)
		if err != nil {
			return Access{}, err
		}
		if seen[key] {
			return Access{}, errors.New(entry.name + " must be distinct")
		}
		seen[key] = true
		*entry.dest = key
	}
	return cfg, nil
}

func validStaffOrigin(value string) bool {
	origin, err := url.Parse(value)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.Opaque != "" ||
		origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || origin.String() != value {
		return false
	}
	return origin.Scheme == "https" || (origin.Scheme == "http" && origin.Hostname() == "localhost")
}

func loadIdentityConfig() (Identity, error) {
	var cfg Identity
	var err error
	cfg.OTPKey, err = readKey("AUTH_OTP_KEY")
	if err != nil {
		return cfg, err
	}
	cfg.ReplayKey, err = readKey("AUTH_REPLAY_KEY")
	if err != nil {
		return cfg, err
	}
	if cfg.OTPKey == cfg.ReplayKey {
		return cfg, errors.New("auth keys must be distinct")
	}
	cfg.TermsVersion, err = readIdentityVersion("AUTH_TERMS_VERSION")
	if err != nil {
		return cfg, err
	}
	cfg.PrivacyVersion, err = readIdentityVersion("AUTH_PRIVACY_VERSION")
	if err != nil {
		return cfg, err
	}
	for _, limit := range []struct {
		name         string
		defaultValue int32
		field        *int32
	}{
		{"AUTH_IP_SENDS_PER_HOUR", 30, &cfg.IPSendsPerHour},
		{"AUTH_DEVICE_SENDS_PER_HOUR", 10, &cfg.DeviceSendsPerHour},
		{"AUTH_IP_VERIFICATIONS_PER_HOUR", 100, &cfg.IPVerificationsPerHour},
		{"AUTH_DEVICE_VERIFICATIONS_PER_HOUR", 30, &cfg.DeviceVerificationsPerHour},
	} {
		*limit.field = limit.defaultValue
		if input := os.Getenv(limit.name); input != "" {
			value, err := strconv.ParseInt(input, 10, 32)
			if err != nil || value <= 0 || value > 10_000 {
				return cfg, errors.New(limit.name + " must be an integer between 1 and 10000")
			}
			*limit.field = int32(value)
		}
	}
	return cfg, nil
}

func readKey(name string) ([32]byte, error) {
	var key [32]byte
	value, path := os.Getenv(name), os.Getenv(name+"_FILE")
	if value != "" && path != "" {
		return key, errors.New(name + " and " + name + "_FILE are mutually exclusive")
	}
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return key, errors.New(name + "_FILE cannot be read")
		}
		value = strings.TrimSpace(string(raw))
	}
	if len(value) != hex.EncodedLen(len(key)) {
		return key, errors.New(name + " requires a 32-byte hex key")
	}
	if _, err := hex.Decode(key[:], []byte(value)); err != nil || key == [32]byte{} {
		return [32]byte{}, errors.New(name + " requires a 32-byte hex key")
	}
	return key, nil
}

func readIdentityVersion(name string) (string, error) {
	value := os.Getenv(name)
	if !utf8.ValidString(value) || strings.TrimSpace(value) != value || value == "" || utf8.RuneCountInString(value) > 80 {
		return "", errors.New(name + " requires a document version of 1 to 80 characters")
	}
	if os.Getenv("APP_ENV") != "dev" && strings.HasPrefix(strings.ToLower(value), "demo") {
		return "", errors.New(name + " must identify a deployment policy")
	}
	return value, nil
}
