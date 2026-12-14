package transport

import (
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type pageResponse[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

type regionResponse struct {
	ID            value.ID         `json:"id"`
	Name          string           `json:"name"`
	Polygon       contract.Polygon `json:"polygon"`
	Enabled       bool             `json:"enabled"`
	Timezone      string           `json:"timezone"`
	OperatorHours json.RawMessage  `json:"operator_hours"`
	Locale        string           `json:"locale"`
}

type contactResponse struct {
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

func projectPage[S, T any](page query.Page[S], project func(S) T) pageResponse[T] {
	response := pageResponse[T]{NextCursor: page.NextCursor}
	if page.Items != nil {
		response.Items = make([]T, len(page.Items))
		for i, item := range page.Items {
			response.Items[i] = project(item)
		}
	}
	return response
}

func projectRegion(r query.Region) regionResponse {
	return regionResponse{
		ID: r.ID, Name: r.Name, Polygon: r.Polygon, Enabled: r.Enabled,
		Timezone: r.Timezone, OperatorHours: r.OperatorHours, Locale: r.Locale,
	}
}

func projectContact(c query.Contact) contactResponse {
	return contactResponse{
		ID: c.ID, RegionID: c.RegionID, Category: c.Category, Capabilities: c.Capabilities,
		OrganizationName: c.OrganizationName, Name: c.Name, Phone: c.Phone, URL: c.URL,
		Hours: c.Hours, VerifiedAt: c.VerifiedAt, ExpiresAt: c.ExpiresAt,
		VerificationStatus: c.VerificationStatus,
	}
}
