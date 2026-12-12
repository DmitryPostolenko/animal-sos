package contract

import (
	"net/mail"
	"regexp"
	"strings"
	"unicode"
)

var localePattern = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

func NormalizeEmail(input string) (string, bool) {
	if strings.ContainsFunc(input, unicode.IsControl) {
		return "", false
	}
	value := strings.ToLower(strings.TrimSpace(input))
	if len(value) == 0 || len(value) > 254 || strings.ContainsFunc(value, func(r rune) bool { return r > unicode.MaxASCII }) {
		return "", false
	}
	address, err := mail.ParseAddress(value)
	return value, err == nil && address.Address == value
}

func ValidLocale(value string) bool { return len(value) <= 35 && localePattern.MatchString(value) }
