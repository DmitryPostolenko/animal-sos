package cases

import (
	"encoding/json"
	"regexp"
	"strconv"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/jackc/pgx/v5/pgtype"
)

// MaxVersion is the largest safe case version on the wire.
const MaxVersion = domain.MaxVersion

var casePhonePattern = regexp.MustCompile(`^\+[1-9][0-9]{1,14}$`)

type casePatch struct {
	AnimalType       *string        `json:"animal_type,omitempty"`
	Situation        *string        `json:"situation,omitempty"`
	Observations     *[]string      `json:"observations,omitempty"`
	Urgency          *string        `json:"urgency,omitempty"`
	ObservedAt       *time.Time     `json:"observed_at,omitempty"`
	Location         *exactLocation `json:"location,omitempty"`
	PrivateLandmark  *patchText     `json:"private_landmark,omitempty"`
	Description      *patchText     `json:"description,omitempty"`
	ReporterIsNearby *bool          `json:"reporter_is_nearby,omitempty"`
	ContactSharing   *contactPatch  `json:"contact_sharing,omitempty"`
}

// A nil patchText leaves the value unchanged. A nil Value clears it.
type patchText struct {
	Value *string `json:"value"`
}

type contactPatch struct {
	Phone             *string     `json:"phone"`
	ShareWithAssignee bool        `json:"share_with_assignee"`
	AssignmentID      pgtype.UUID `json:"assignment_id"`
}

func parseCasePatch(raw []byte) (casePatch, bool) {
	var patch casePatch
	var observedAt *string
	var location, landmark, description, contact json.RawMessage
	fields := map[string]createField{
		"animal_type":        {target: &patch.AnimalType, optional: true},
		"situation":          {target: &patch.Situation, optional: true},
		"observations":       {target: &patch.Observations, optional: true},
		"urgency":            {target: &patch.Urgency, optional: true},
		"observed_at":        {target: &observedAt, optional: true},
		"location":           {target: &location, optional: true},
		"private_landmark":   {target: &landmark, optional: true, nullable: true},
		"description":        {target: &description, optional: true, nullable: true},
		"reporter_is_nearby": {target: &patch.ReporterIsNearby, optional: true},
		"contact_sharing":    {target: &contact, optional: true},
	}
	fieldCount := len(fields)
	if !decodeCreateObject(raw, fields) || len(fields) == fieldCount {
		return casePatch{}, false
	}
	if (patch.AnimalType != nil && !validAnimalType(*patch.AnimalType)) ||
		(patch.Situation != nil && !validSituation(*patch.Situation)) ||
		(patch.Observations != nil && !normalizeObservations(*patch.Observations)) ||
		(patch.Urgency != nil && !validUrgency(*patch.Urgency)) {
		return casePatch{}, false
	}
	if observedAt != nil {
		instant, ok := parseObservationTime(*observedAt)
		if !ok {
			return casePatch{}, false
		}
		patch.ObservedAt = &instant
	}
	if location != nil {
		parsed, ok := parseCreateLocation(location)
		if !ok {
			return casePatch{}, false
		}
		patch.Location = &parsed
	}
	var ok bool
	patch.PrivateLandmark, ok = parsePatchText(landmark, 300)
	if !ok {
		return casePatch{}, false
	}
	patch.Description, ok = parsePatchText(description, 2000)
	if !ok {
		return casePatch{}, false
	}
	if contact != nil {
		parsed, ok := parseContactPatch(contact)
		if !ok {
			return casePatch{}, false
		}
		patch.ContactSharing = &parsed
	}
	return patch, true
}

func parsePatchText(raw []byte, limit int) (*patchText, bool) {
	if raw == nil {
		return nil, true
	}
	var value *string
	if json.Unmarshal(raw, &value) != nil || !validPrivateText(value, limit) {
		return nil, false
	}
	return &patchText{Value: value}, true
}

func parseContactPatch(raw []byte) (contactPatch, bool) {
	var contact contactPatch
	var assignment *string
	if !decodeCreateObject(raw, map[string]createField{
		"phone":               {target: &contact.Phone, nullable: true},
		"share_with_assignee": {target: &contact.ShareWithAssignee},
		"assignment_id":       {target: &assignment, optional: true},
	}) || (contact.Phone != nil && !casePhonePattern.MatchString(*contact.Phone)) {
		return contactPatch{}, false
	}
	if !contact.ShareWithAssignee {
		return contact, assignment == nil
	}
	if contact.Phone == nil || assignment == nil {
		return contactPatch{}, false
	}
	contact.AssignmentID = caseUUID(*assignment)
	return contact, contact.AssignmentID.Valid
}

func casePatchVersion(values []string) (int64, error) {
	if len(values) == 0 {
		return 0, versionRequired
	}
	if len(values) != 1 {
		return 0, invalidInput
	}
	value := values[0]
	if len(value) < 3 || len(value) > 18 || value[0] != '"' || value[len(value)-1] != '"' || value[1] == '0' {
		return 0, invalidInput
	}
	digits := value[1 : len(value)-1]
	for _, digit := range digits {
		if digit < '0' || digit > '9' {
			return 0, invalidInput
		}
	}
	version, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || version > MaxVersion {
		return 0, invalidInput
	}
	return version, nil
}
