package config

import (
	"errors"
	"os"
	"strings"
)

type Mail struct{ Mode, Address, From, Username, Password string }

func ReadMail(environment string) (Mail, error) {
	mode := os.Getenv("SMTP_MODE")
	switch {
	case mode == "off":
		return Mail{}, nil
	case environment == "dev" && (mode == "" || mode == "mailpit"):
		return Mail{Mode: "mailpit"}, nil
	case mode == "":
		return Mail{}, nil
	case mode == "tls":
		var password string
		path := os.Getenv("SMTP_PASSWORD_FILE")
		if path != "" {
			raw, err := os.ReadFile(path)
			if err != nil {
				return Mail{}, errors.New("SMTP_PASSWORD_FILE cannot be read")
			}
			password = strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
			if password == "" {
				return Mail{}, errors.New("SMTP_PASSWORD_FILE is empty")
			}
		}
		return Mail{Mode: "tls", Address: os.Getenv("SMTP_ADDR"), From: os.Getenv("SMTP_FROM"), Username: os.Getenv("SMTP_USERNAME"), Password: password}, nil
	default:
		return Mail{}, errors.New("SMTP_MODE must be off, tls or development-only mailpit")
	}
}
