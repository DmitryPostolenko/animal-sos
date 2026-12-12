package query

import (
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

type Region struct {
	ID            value.ID         `json:"id"`
	Name          string           `json:"name"`
	Polygon       contract.Polygon `json:"polygon"`
	Enabled       bool             `json:"enabled"`
	Timezone      string           `json:"timezone"`
	OperatorHours json.RawMessage  `json:"operator_hours"`
	Locale        string           `json:"locale"`
}

type Contact struct {
	ID                 value.ID        `json:"id"`
	RegionID           value.ID        `json:"region_id"`
	Category           string          `json:"category"`
	Capabilities       []string        `json:"capabilities"`
	OrganizationName   *string         `json:"organization_name"`
	Name               string          `json:"name"`
	Phone              *string         `json:"phone"`
	URL                *string         `json:"url"`
	Hours              json.RawMessage `json:"hours"`
	VerifiedAt         *time.Time      `json:"verified_at"`
	ExpiresAt          *time.Time      `json:"expires_at"`
	VerificationStatus string          `json:"verification_status"`
}
