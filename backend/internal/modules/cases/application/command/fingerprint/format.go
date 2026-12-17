// Package fingerprint preserves the existing v1 Case command receipt bytes.
// Field names, omission and order are part of the stored digest.
package fingerprint

import (
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Location struct {
	geo.Point
	Source    string   `json:"source"`
	AccuracyM *float64 `json:"accuracy_m"`
}

type Create struct {
	ClientRequestID  value.ID  `json:"client_request_id"`
	AnimalType       string    `json:"animal_type"`
	Situation        string    `json:"situation"`
	Observations     []string  `json:"observations"`
	Urgency          string    `json:"urgency"`
	ObservedAt       time.Time `json:"observed_at"`
	Location         Location  `json:"location"`
	PrivateLandmark  *string   `json:"private_landmark"`
	Description      *string   `json:"description"`
	ReporterIsNearby bool      `json:"reporter_is_nearby"`
	RelatedCaseID    value.ID  `json:"related_case_id"`
	UGCRulesVersion  string    `json:"ugc_rules_version"`
}

type Patch struct {
	AnimalType       *string       `json:"animal_type,omitempty"`
	Situation        *string       `json:"situation,omitempty"`
	Observations     *[]string     `json:"observations,omitempty"`
	Urgency          *string       `json:"urgency,omitempty"`
	ObservedAt       *time.Time    `json:"observed_at,omitempty"`
	Location         *Location     `json:"location,omitempty"`
	PrivateLandmark  *PatchText    `json:"private_landmark,omitempty"`
	Description      *PatchText    `json:"description,omitempty"`
	ReporterIsNearby *bool         `json:"reporter_is_nearby,omitempty"`
	ContactSharing   *ContactPatch `json:"contact_sharing,omitempty"`
}

type PatchText struct {
	Value *string `json:"value"`
}

type ContactPatch struct {
	Phone             *string  `json:"phone"`
	ShareWithAssignee bool     `json:"share_with_assignee"`
	AssignmentID      value.ID `json:"assignment_id"`
}

type Observation struct {
	Observations []string  `json:"observations"`
	ObservedAt   time.Time `json:"observed_at"`
	PrivateNote  *string   `json:"private_note"`
}

type AssignmentInput struct {
	CaseID  value.ID `json:"case_id"`
	Version int64    `json:"version"`
	Reason  string   `json:"reason"`
}

type Edit struct {
	CaseID  value.ID `json:"case_id"`
	Version int64    `json:"version"`
	Patch   Patch    `json:"patch"`
}

type Follow struct {
	CaseID      value.ID     `json:"case_id"`
	Observation *Observation `json:"observation"`
}
