package contract

// Failure exposes safe case outcomes. The caller selects a transport status.
type Failure struct {
	Code       string
	RetryAfter int
}

func (e *Failure) Error() string { return e.Code }

var (
	ErrInvalid              = &Failure{Code: "VALIDATION_FAILED"}
	ErrOutsideCoverage      = &Failure{Code: "OUTSIDE_SERVICE_AREA"}
	ErrReadOnly             = &Failure{Code: "SERVICE_READ_ONLY"}
	ErrNotFound             = &Failure{Code: "NOT_FOUND"}
	ErrDocumentsChanged     = &Failure{Code: "DOCUMENT_VERSION_CONFLICT"}
	ErrKeyReused            = &Failure{Code: "IDEMPOTENCY_KEY_REUSED"}
	ErrDraftReused          = &Failure{Code: "CLIENT_REQUEST_ID_REUSED"}
	ErrInProgress           = &Failure{Code: "REQUEST_IN_PROGRESS", RetryAfter: 2}
	ErrUnavailable          = &Failure{Code: "PROVIDER_UNAVAILABLE"}
	ErrAssignmentDenied     = &Failure{Code: "ACCESS_DENIED"}
	ErrAlreadyAssigned      = &Failure{Code: "CASE_ALREADY_ASSIGNED"}
	ErrBlockChanged         = &Failure{Code: "BLOCK_STATE_CHANGED"}
	ErrVersionRequired      = &Failure{Code: "VERSION_REQUIRED"}
	ErrVersionConflict      = &Failure{Code: "VERSION_CONFLICT"}
	ErrTransition           = &Failure{Code: "TRANSITION_NOT_ALLOWED"}
	ErrReassignmentRequired = &Failure{Code: "CASE_REASSIGNMENT_REQUIRED"}
	ErrAssignmentChanged    = &Failure{Code: "CASE_ASSIGNMENT_CHANGED"}
	ErrZoomIn               = &Failure{Code: "ZOOM_IN_REQUIRED"}
)
