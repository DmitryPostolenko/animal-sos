package command

import (
	"encoding/json"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command/fingerprint"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func publicationBytes(in Create) ([]byte, error) {
	return json.Marshal(fingerprint.Create{
		ClientRequestID: in.ClientRequestID, AnimalType: in.AnimalType, Situation: in.Situation,
		Observations: in.Observations, Urgency: in.Urgency, ObservedAt: in.ObservedAt, Location: fingerprint.Location(in.Location),
		PrivateLandmark: in.PrivateLandmark, Description: in.Description, ReporterIsNearby: in.ReporterIsNearby,
		RelatedCaseID: in.RelatedCaseID, UGCRulesVersion: in.UGCRulesVersion,
	})
}

func editBytes(id value.ID, version int64, in Patch) ([]byte, error) {
	return json.Marshal(fingerprint.Edit{CaseID: id, Version: version, Patch: fingerprint.Patch{
		AnimalType: in.AnimalType, Situation: in.Situation, Observations: in.Observations, Urgency: in.Urgency,
		ObservedAt: in.ObservedAt, Location: (*fingerprint.Location)(in.Location),
		PrivateLandmark: (*fingerprint.PatchText)(in.PrivateLandmark), Description: (*fingerprint.PatchText)(in.Description),
		ReporterIsNearby: in.ReporterIsNearby, ContactSharing: (*fingerprint.ContactPatch)(in.ContactSharing),
	}})
}

func followBytes(id value.ID, in *Observation) ([]byte, error) {
	return json.Marshal(fingerprint.Follow{CaseID: id, Observation: (*fingerprint.Observation)(in)})
}

func assignmentBytes(in AssignmentInput) ([]byte, error) {
	return json.Marshal(fingerprint.AssignmentInput(in))
}
