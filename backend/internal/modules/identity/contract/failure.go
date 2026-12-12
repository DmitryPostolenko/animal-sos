package contract

// Failure contains only a public error code and a retry delay in seconds.
type Failure struct {
	Code       string
	RetryAfter int
}

func (e *Failure) Error() string { return e.Code }

func (e *Failure) PublicFailure() (string, int) { return e.Code, e.RetryAfter }

var (
	ErrInvalid     = &Failure{Code: "VALIDATION_FAILED"}
	ErrChallenge   = &Failure{Code: "AUTH_CHALLENGE_INVALID"}
	ErrRequired    = &Failure{Code: "AUTH_REQUIRED"}
	ErrRefresh     = &Failure{Code: "REFRESH_INVALID"}
	ErrDocuments   = &Failure{Code: "DOCUMENT_VERSION_CONFLICT"}
	ErrKeyUsed     = &Failure{Code: "IDEMPOTENCY_KEY_REUSED"}
	ErrUnavailable = &Failure{Code: "PROVIDER_UNAVAILABLE"}
)
