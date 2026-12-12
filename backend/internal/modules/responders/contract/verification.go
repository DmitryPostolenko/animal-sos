package contract

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	ErrTransition = errors.New("review transition denied")
	ErrArea       = errors.New("review area changed")
	ErrCapability = errors.New("invalid review capabilities")
)

type Verification interface {
	Decide(context.Context, Applicant, Decision) (Review, error)
	Lookup(ctx context.Context, review, applicant, actor value.ID) (Review, error)
}

type Area struct {
	Lat, Lon float64
	Radius   int32
}

// Applicant is the scoped, locked snapshot from the staff directory.
type Applicant struct {
	ID, Region, ProposalID value.ID
	Status                 string
	Current, Proposal      *Area
	Requested              []string
}

type Decision struct {
	Actor           value.ID
	Outcome, Reason string
	Selected        *string
	Approved        []string
}

type Review struct {
	ID                   value.ID  `json:"id"`
	ReviewerID           value.ID  `json:"reviewer_id"`
	ReviewedAt           time.Time `json:"reviewed_at"`
	Reason               string    `json:"reason"`
	Outcome              string    `json:"outcome"`
	ApprovedCapabilities []string  `json:"approved_capabilities"`
}
