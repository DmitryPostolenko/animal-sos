package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const (
	pendingTTL = 5 * time.Minute
	sessionTTL = 8 * time.Hour
	stepUpTTL  = 5 * time.Minute
)

type Failure struct {
	Code       string
	RetryAfter int
}

func (p *Failure) Error() string { return p.Code }

var ErrBusy = errors.New("wait limit exceeded")
var (
	ErrInvalidInput       = &Failure{Code: "VALIDATION_FAILED"}
	errAuthRequired       = &Failure{Code: "AUTH_REQUIRED"}
	ErrChallengeInvalid   = &Failure{Code: "AUTH_CHALLENGE_INVALID"}
	errMfaInvalid         = &Failure{Code: "STAFF_MFA_INVALID"}
	errAccessDenied       = &Failure{Code: "ACCESS_DENIED"}
	ErrCSRFInvalid        = &Failure{Code: "CSRF_INVALID"}
	errStepUpRequired     = &Failure{Code: "STAFF_STEP_UP_REQUIRED"}
	errEnrollmentConflict = &Failure{Code: "STAFF_ENROLLMENT_CONFLICT"}
)

type Work[P any] func(context.Context, func(context.Context, P) error) error
type Access struct{ Digest func(string, []byte) []byte }

func ParseID(input string) value.ID { return value.ParseID(input) }
func (s Access) CSRF(token string) string {
	return base64.RawURLEncoding.EncodeToString(s.Digest("staff-csrf", []byte(token)))
}

func (s Access) CheckCSRF(credentials Credentials, token string) error {
	values := credentials.CSRF
	if !credentials.SameOrigin || len(values) != 1 || !hmac.Equal([]byte(values[0]), []byte(s.CSRF(token))) {
		return ErrCSRFInvalid
	}
	return nil
}

func staffTokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

type Credentials struct {
	Session, Pending string
	SameOrigin       bool
	CSRF             []string
}
