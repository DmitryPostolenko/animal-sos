package contract

import (
	"errors"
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

var ErrInvalidContactChange = errors.New("invalid regional contact change")

// ContactTextChange distinguishes an omitted field from an explicit clear.
type ContactTextChange struct {
	Present bool
	Value   *string
}

// ContactChange contains only the fields that geo can mutate.
type ContactChange struct {
	Category         *string
	Capabilities     *[]string
	OrganizationName ContactTextChange
	IndividualName   ContactTextChange
	Phone            ContactTextChange
	URL              ContactTextChange
	Hours            *Hours
	VerifiedAt       *time.Time
	ExpiresAt        *time.Time
}
