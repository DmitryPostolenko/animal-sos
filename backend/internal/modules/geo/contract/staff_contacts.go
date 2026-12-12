package contract

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ContactRecord struct {
	StaffContact
	IndividualName *string `json:"-"`
	Removed        bool    `json:"-"`
}

type StaffContact struct {
	ID                 value.ID  `json:"id"`
	RegionID           value.ID  `json:"region_id"`
	Category           string    `json:"category"`
	Capabilities       []string  `json:"capabilities"`
	OrganizationName   *string   `json:"organization_name"`
	Name               string    `json:"name"`
	Phone              *string   `json:"phone"`
	URL                *string   `json:"url"`
	Hours              Hours     `json:"hours"`
	VerifiedAt         time.Time `json:"verified_at"`
	ExpiresAt          time.Time `json:"expires_at"`
	VerificationStatus string    `json:"verification_status"`
	IsDemo             bool      `json:"is_demo"`
}

type StaffContactPageParams struct {
	GlobalScope bool
	Regions     []value.ID
	RegionID    value.ID
	Category    string
	Status      string
	After       value.ID
	Limit       int
}

type StaffInsertContactParams struct {
	RegionID         value.ID
	Category         string
	Capabilities     []string
	OrganizationName *string
	IndividualName   *string
	Phone            *string
	URL              *string
	Hours            Hours
	VerifiedAt       time.Time
	ExpiresAt        time.Time
	IsDemo           bool
}

type StaffUpdateContactParams struct {
	ID               value.ID
	Category         string
	Capabilities     []string
	OrganizationName *string
	IndividualName   *string
	Phone            *string
	URL              *string
	Hours            Hours
	VerifiedAt       time.Time
	ExpiresAt        time.Time
	IsDemo           bool
}
