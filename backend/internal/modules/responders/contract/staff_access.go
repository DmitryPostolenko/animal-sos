package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Applicants is bound to the caller transaction after staff authorization.
type Applicants interface {
	LockCandidateAccount(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (value.ID, error)
	LockCandidateProfile(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (value.ID, error)
	ResponderPage(ctx context.Context, p StaffResponderPageParams) ([]StaffResponderItem, error)
	Responder(ctx context.Context, id value.ID, globalScope bool, regions []value.ID, lock bool) (StaffResponderResult, error)
	LockApplicant(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (value.ID, error)
	VerificationContact(ctx context.Context, id value.ID) (StaffVerificationContactResult, error)
}
