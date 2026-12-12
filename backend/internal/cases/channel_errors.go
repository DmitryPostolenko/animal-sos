package cases

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/jackc/pgx/v5/pgconn"
)

type caseProblem struct {
	status     int
	code       string
	retryAfter int
}

func (p *caseProblem) Error() string { return p.code }

var (
	invalidInput = &caseProblem{status: 400, code: "VALIDATION_FAILED"}
	notFound     = &caseProblem{status: 404, code: "NOT_FOUND"}
	inProgress   = &caseProblem{status: 409, code: "REQUEST_IN_PROGRESS", retryAfter: 2}
	unavailable  = &caseProblem{status: 503, code: "PROVIDER_UNAVAILABLE"}
)

func caseFailure(err error) *caseProblem {
	var problem *caseProblem
	if !errors.As(err, &problem) {
		var pgErr *pgconn.PgError
		if status, code, retry := httpapi.AuthFailure(err); status != 0 {
			problem = &caseProblem{status: status, code: code, retryAfter: retry}
		} else if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			problem = inProgress
		} else {
			problem = unavailable
		}
	}
	return problem
}

func (s *Handler) digest(purpose string, data []byte) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte(purpose + "\x00"))
	mac.Write(data)
	return mac.Sum(nil)
}
