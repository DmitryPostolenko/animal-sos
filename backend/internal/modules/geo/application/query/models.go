package query

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Page[T any] struct {
	Items      []T
	NextCursor *string
}

type Region struct {
	ID            value.ID
	Name          string
	Polygon       contract.Polygon
	Enabled       bool
	Timezone      string
	OperatorHours []byte
	Locale        string
}

type Contact struct {
	ID                 value.ID
	RegionID           value.ID
	Category           string
	Capabilities       []string
	OrganizationName   *string
	Name               string
	Phone              *string
	URL                *string
	Hours              []byte
	VerifiedAt         *time.Time
	ExpiresAt          *time.Time
	VerificationStatus string
}
