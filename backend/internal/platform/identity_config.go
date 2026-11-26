package platform

import (
	"encoding/hex"
	"errors"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
)

func loadIdentityConfig() (identity.Config, error) {
	var cfg identity.Config
	var err error
	cfg.OTPKey, err = readIdentityKey("AUTH_OTP_KEY")
	if err != nil {
		return cfg, err
	}
	cfg.ReplayKey, err = readIdentityKey("AUTH_REPLAY_KEY")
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

func readIdentityKey(name string) ([32]byte, error) {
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

func loadCodeMailer(environment string) (identity.CodeMailer, error) {
	mode := os.Getenv("SMTP_MODE")
	switch {
	case mode == "off":
		return identity.CodeMailer{}, nil
	case environment == "dev" && (mode == "" || mode == "mailpit"):
		return identity.MailpitCodeMailer(), nil
	case mode == "":
		return identity.CodeMailer{}, nil
	case mode == "tls":
		var password string
		path := os.Getenv("SMTP_PASSWORD_FILE")
		if path != "" {
			raw, err := os.ReadFile(path)
			if err != nil {
				return identity.CodeMailer{}, errors.New("SMTP_PASSWORD_FILE cannot be read")
			}
			password = strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
			if password == "" {
				return identity.CodeMailer{}, errors.New("SMTP_PASSWORD_FILE is empty")
			}
		}
		return identity.TLSCodeMailer(os.Getenv("SMTP_ADDR"), os.Getenv("SMTP_FROM"), os.Getenv("SMTP_USERNAME"), password)
	default:
		return identity.CodeMailer{}, errors.New("SMTP_MODE must be off, tls or development-only mailpit")
	}
}
