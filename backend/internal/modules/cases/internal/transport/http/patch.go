package transport

import (
	"encoding/json"
	"regexp"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var casePhonePattern = regexp.MustCompile(`^\+[1-9][0-9]{1,14}$`)

func parseCasePatch(raw []byte) (command.Patch, bool) {
	var patch command.Patch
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
		return command.Patch{}, false
	}
	if (patch.AnimalType != nil && !validAnimalType(*patch.AnimalType)) ||
		(patch.Situation != nil && !validSituation(*patch.Situation)) ||
		(patch.Observations != nil && !normalizeObservations(*patch.Observations)) ||
		(patch.Urgency != nil && !validUrgency(*patch.Urgency)) {
		return command.Patch{}, false
	}
	if observedAt != nil {
		instant, ok := parseObservationTime(*observedAt)
		if !ok {
			return command.Patch{}, false
		}
		patch.ObservedAt = &instant
	}
	if location != nil {
		parsed, ok := parseCreateLocation(location)
		if !ok {
			return command.Patch{}, false
		}
		patch.Location = &parsed
	}
	var ok bool
	patch.PrivateLandmark, ok = parsePatchText(landmark, 300)
	if !ok {
		return command.Patch{}, false
	}
	patch.Description, ok = parsePatchText(description, 2000)
	if !ok {
		return command.Patch{}, false
	}
	if contact != nil {
		parsed, ok := parseContactPatch(contact)
		if !ok {
			return command.Patch{}, false
		}
		patch.ContactSharing = &parsed
	}
	return patch, true
}

func parsePatchText(raw []byte, limit int) (*command.PatchText, bool) {
	if raw == nil {
		return nil, true
	}
	var value *string
	if json.Unmarshal(raw, &value) != nil || !validPrivateText(value, limit) {
		return nil, false
	}
	return &command.PatchText{Value: value}, true
}

func parseContactPatch(raw []byte) (command.ContactPatch, bool) {
	var contact command.ContactPatch
	var assignment *string
	if !decodeCreateObject(raw, map[string]createField{
		"phone":               {target: &contact.Phone, nullable: true},
		"share_with_assignee": {target: &contact.ShareWithAssignee},
		"assignment_id":       {target: &assignment, optional: true},
	}) || (contact.Phone != nil && !casePhonePattern.MatchString(*contact.Phone)) {
		return command.ContactPatch{}, false
	}
	if !contact.ShareWithAssignee {
		return contact, assignment == nil
	}
	if contact.Phone == nil || assignment == nil {
		return command.ContactPatch{}, false
	}
	contact.AssignmentID = value.ParseID(*assignment)
	return contact, contact.AssignmentID.Valid
}
