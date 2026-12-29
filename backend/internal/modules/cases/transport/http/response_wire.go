package transport

import (
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/query"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Keep public, eligible, closed and private projections independently typed.
// Never derive a public projection from a participant response.
type publicCaseResponse struct {
	ID               value.ID   `json:"id"`
	AnimalType       string     `json:"animal_type"`
	Situation        string     `json:"situation"`
	Status           string     `json:"status"`
	ObservedAt       time.Time  `json:"observed_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	ApproximatePoint *geo.Point `json:"approximate_point"`
	District         *string    `json:"district"`
}

type eligibleCaseResponse struct {
	publicCaseResponse
	Observations         []string        `json:"observations"`
	Urgency              string          `json:"urgency"`
	Version              int64           `json:"version"`
	ApproximateDistanceM *int32          `json:"approximate_distance_m"`
	MediaPlaceholders    json.RawMessage `json:"media_placeholders"`
}

type closedCaseResponse struct {
	ID           value.ID  `json:"id"`
	Status       string    `json:"status"`
	ClosedAt     time.Time `json:"closed_at"`
	Outcome      *string   `json:"outcome"`
	CancelReason *string   `json:"cancel_reason"`
}

type locationResponse struct {
	geo.Point
	Source    string   `json:"source"`
	AccuracyM *float64 `json:"accuracy_m"`
}

type assignmentResponse struct {
	ID                   value.ID  `json:"id"`
	ResponderID          value.ID  `json:"responder_id"`
	ResponderDisplayName *string   `json:"responder_display_name"`
	OrganizationID       value.ID  `json:"organization_id"`
	StartedAt            time.Time `json:"started_at"`
}

type participantCaseResponse struct {
	ID                 value.ID            `json:"id"`
	AnimalType         string              `json:"animal_type"`
	Situation          string              `json:"situation"`
	Status             string              `json:"status"`
	ObservedAt         time.Time           `json:"observed_at"`
	UpdatedAt          time.Time           `json:"updated_at"`
	ApproximatePoint   *geo.Point          `json:"approximate_point"`
	District           *string             `json:"district"`
	Version            int64               `json:"version"`
	RegionID           value.ID            `json:"region_id"`
	Observations       []string            `json:"observations"`
	Urgency            string              `json:"urgency"`
	ResponseState      string              `json:"response_state"`
	CoordinationReview string              `json:"coordination_review,omitempty"`
	Location           *locationResponse   `json:"location"`
	LocationUpdatedAt  *time.Time          `json:"location_updated_at"`
	PrivateLandmark    *string             `json:"private_landmark"`
	Description        *string             `json:"description"`
	ReporterIsNearby   bool                `json:"reporter_is_nearby"`
	Assignment         *assignmentResponse `json:"assignment"`
	Media              json.RawMessage     `json:"media"`
	ClosedAt           *time.Time          `json:"closed_at"`
	Outcome            *string             `json:"outcome"`
	OutcomeNote        *string             `json:"outcome_note"`
	CancelReason       *string             `json:"cancel_reason"`
	RelatedCaseID      value.ID            `json:"related_case_id"`
	DuplicateOfCaseID  value.ID            `json:"duplicate_of_case_id"`
	ReporterPhone      *string             `json:"reporter_phone"`
	ReporterID         value.ID            `json:"reporter_id"`
}

type eventObservationResponse struct {
	Observations []string  `json:"observations"`
	ObservedAt   time.Time `json:"observed_at"`
	PrivateNote  *string   `json:"private_note"`
}

type safeEventResponse struct {
	ID        value.ID  `json:"id"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
}

type participantEventResponse struct {
	safeEventResponse
	ActorLabel  *string                   `json:"actor_label"`
	Outcome     *string                   `json:"outcome"`
	Observation *eventObservationResponse `json:"observation"`
}

type reviewReceiptResponse struct {
	ID        value.ID  `json:"id"`
	CaseID    value.ID  `json:"case_id"`
	Type      string    `json:"type"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"created_at"`
}

type witnessResponse struct {
	ID        value.ID  `json:"id"`
	CaseID    value.ID  `json:"case_id"`
	CreatedAt time.Time `json:"created_at"`
}

type blockCaseResponse struct {
	ID     value.ID `json:"id"`
	Status string   `json:"status"`
}

type blockResponse struct {
	Blocked       bool                `json:"blocked"`
	AffectedCases []blockCaseResponse `json:"affected_cases"`
}

type pageResponse[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

type timelineResponse[T any] struct {
	View string `json:"view"`
	pageResponse[T]
}

type scopedPageResponse struct {
	Scope string `json:"scope"`
	pageResponse[any]
}

func mapItems[T, U any](items []T, present func(T) U) []U {
	if items == nil {
		return nil
	}
	out := make([]U, len(items))
	for i, item := range items {
		out[i] = present(item)
	}
	return out
}

func presentPage[T, U any](in model.Page[T], present func(T) U) pageResponse[U] {
	return pageResponse[U]{Items: mapItems(in.Items, present), NextCursor: in.NextCursor}
}

func presentPublic(in model.PublicCase) publicCaseResponse { return publicCaseResponse(in) }

func presentParticipant(in model.ParticipantCase) participantCaseResponse {
	return participantCaseResponse{
		ID:                 in.ID,
		AnimalType:         in.AnimalType,
		Situation:          in.Situation,
		Status:             in.Status,
		ObservedAt:         in.ObservedAt,
		UpdatedAt:          in.UpdatedAt,
		ApproximatePoint:   in.ApproximatePoint,
		District:           in.District,
		Version:            in.Version,
		RegionID:           in.RegionID,
		Observations:       in.Observations,
		Urgency:            in.Urgency,
		CoordinationReview: in.CoordinationReview,
		ResponseState:      in.ResponseState,
		Location:           (*locationResponse)(in.Location),
		LocationUpdatedAt:  in.LocationUpdatedAt,
		PrivateLandmark:    in.PrivateLandmark,
		Description:        in.Description,
		ReporterIsNearby:   in.ReporterIsNearby,
		Assignment:         (*assignmentResponse)(in.Assignment),
		Media:              in.Media,
		ClosedAt:           in.ClosedAt,
		Outcome:            in.Outcome,
		OutcomeNote:        in.OutcomeNote,
		CancelReason:       in.CancelReason,
		RelatedCaseID:      in.RelatedCaseID,
		DuplicateOfCaseID:  in.DuplicateOfCaseID,
		ReporterPhone:      in.ReporterPhone,
		ReporterID:         in.ReporterID,
	}
}

func presentDetail(in model.Detail) any {
	switch v := in.(type) {
	case model.PublicCase:
		return publicCaseResponse(v)
	case *model.PublicCase:
		return (*publicCaseResponse)(v)
	case model.EligibleCase:
		return eligibleCaseResponse{
			publicCaseResponse: publicCaseResponse(v.PublicCase), Observations: v.Observations, Urgency: v.Urgency,
			Version: v.Version, ApproximateDistanceM: v.ApproximateDistanceM, MediaPlaceholders: v.MediaPlaceholders,
		}
	case model.ClosedCase:
		return closedCaseResponse(v)
	case model.ParticipantCase:
		return presentParticipant(v)
	default:
		return nil
	}
}

func presentParticipantEvent(in model.ParticipantEvent) participantEventResponse {
	return participantEventResponse{
		safeEventResponse: safeEventResponse(in.SafeEvent), ActorLabel: in.ActorLabel,
		Outcome: in.Outcome, Observation: (*eventObservationResponse)(in.Observation),
	}
}

func presentSafeEvent(in model.SafeEvent) safeEventResponse { return safeEventResponse(in) }

func presentTimeline(in query.EventPage) any {
	switch v := in.(type) {
	case query.Timeline[model.SafeEvent]:
		return timelineResponse[safeEventResponse]{View: v.View, pageResponse: presentPage(v.Page, presentSafeEvent)}
	case query.Timeline[model.ParticipantEvent]:
		return timelineResponse[participantEventResponse]{View: v.View, pageResponse: presentPage(v.Page, presentParticipantEvent)}
	default:
		return nil
	}
}

func presentScoped(in query.ScopedPage) scopedPageResponse {
	return scopedPageResponse{Scope: in.Scope, pageResponse: presentPage(in.Page, presentDetail)}
}

func presentBlockCase(in command.BlockCase) blockCaseResponse { return blockCaseResponse(in) }
