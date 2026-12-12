package contract

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffResponderSummary struct {
	ID                    value.ID  `json:"id"`
	RegionID              value.ID  `json:"region_id"`
	VerificationStatus    string    `json:"verification_status"`
	RequestedCapabilities []string  `json:"requested_capabilities"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type StaffResponderItem struct {
	StaffResponderSummary
	AreaReviewPending bool `json:"area_review_pending"`
}

type StaffResponderPageParams struct {
	GlobalScope       bool
	Regions           []value.ID
	RegionID          value.ID
	Status            string
	AreaReviewPending *bool
	After             value.ID
	Limit             int
}

type StaffResponderResult struct {
	ID                    value.ID
	RegionID              value.ID
	VerificationStatus    string
	RequestedCapabilities []string
	UpdatedAt             time.Time
	DisplayName           string
	OrganizationName      *string
	Lat                   *float64
	Lon                   *float64
	RadiusM               *int
	ApprovedCapabilities  []string
	Availability          string
	ProposalID            value.ID
	ProposalLat           *float64
	ProposalLon           *float64
	ProposalRadius        *int
}

type StaffVerificationContactResult struct {
	Type  string
	Value string
}
