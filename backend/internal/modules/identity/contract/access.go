package contract

import (
	"context"
	"regexp"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Credentials records malformed attempts separately from anonymous requests.
type Credentials struct {
	supplied bool
	token    string
}

func (c Credentials) Supplied() bool { return c.supplied }
func (c Credentials) Token() string  { return c.token }

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43,256}$`)

func Bearer(values []string) Credentials {
	c := Credentials{supplied: len(values) != 0}
	if len(values) == 1 {
		scheme, token, ok := strings.Cut(values[0], " ")
		if ok && strings.EqualFold(scheme, "Bearer") && ValidToken(token) {
			c.token = token
		}
	}
	return c
}

type ActiveAccount func(context.Context, Credentials) (value.ID, error)

func ValidToken(token string) bool { return tokenPattern.MatchString(token) }
