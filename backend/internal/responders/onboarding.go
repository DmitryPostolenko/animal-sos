package responders

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/responders/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/responders/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type pilotOnboarding struct {
	Intent       string      `json:"usage_intent"`
	RegionID     pgtype.UUID `json:"region_id"`
	AreaCenter   *geo.Point  `json:"area_center"`
	RadiusM      *int32      `json:"radius_m"`
	Availability *string     `json:"availability"`
}

func readPilotOnboarding(raw []byte) (pilotOnboarding, bool) {
	var command pilotOnboarding
	var payload struct {
		RegionID *string `json:"region_id"`
		*pilotOnboarding
	}
	payload.pilotOnboarding = &command
	if decodeObject(raw, &payload, "", "usage_intent", "region_id", "area_center", "radius_m", "availability") != nil {
		return command, false
	}
	hasArea := command.AreaCenter != nil
	if hasArea != (payload.RegionID != nil) || hasArea != (command.RadiusM != nil) {
		return command, false
	}
	if hasArea && (!uuidPattern.MatchString(*payload.RegionID) || command.RegionID.Scan(*payload.RegionID) != nil ||
		!validRadius(*command.RadiusM) || command.Availability == nil) {
		return command, false
	}
	if command.Availability != nil && !validAvailability(*command.Availability) {
		return command, false
	}
	switch command.Intent {
	case "request_help":
		return command, !hasArea && command.Availability == nil
	case "offer_help", "both":
		return command, true
	default:
		return command, false
	}
}

func (command pilotOnboarding) apply(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) error {
	current, err := q.LockResponderProfileStatus(ctx, actor)
	hasProfile := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	store := enrollmentStore{q: q, actor: actor, command: command}
	request := domain.Enrollment{Intent: command.Intent, HasArea: command.AreaCenter != nil, Availability: command.Availability}
	err = application.Onboard(ctx, store, request, hasProfile, current.VerificationStatus)
	switch {
	case errors.Is(err, application.ErrAreaRequired):
		return invalidInput
	case errors.Is(err, application.ErrAreaConflict):
		return applicationConflict
	}
	return err
}

type enrollmentStore struct {
	q       *sqlc.Queries
	actor   pgtype.UUID
	command pilotOnboarding
}

func (s enrollmentStore) Enroll(ctx context.Context) error {
	command := s.command
	if command.AreaCenter == nil || command.RadiusM == nil || command.Availability == nil {
		return invalidInput
	}
	if err := validateArea(ctx, s.q, command.RegionID, *command.AreaCenter, *command.RadiusM); err != nil {
		return err
	}
	return s.q.EnrollOrdinaryResponder(ctx, sqlc.EnrollOrdinaryResponderParams{
		UserID: s.actor, RegionID: command.RegionID, Lon: command.AreaCenter.Lon, Lat: command.AreaCenter.Lat,
		RadiusM: pgtype.Int4{Int32: *command.RadiusM, Valid: true}, Availability: *command.Availability,
	})
}

func (s enrollmentStore) SetAvailability(ctx context.Context, state string) error {
	return s.q.UpdateResponderPreferences(ctx, sqlc.UpdateResponderPreferencesParams{UserID: s.actor, Availability: optionalText(&state)})
}

func (s enrollmentStore) RecordIntent(ctx context.Context, intent string) error {
	return s.q.RecordPilotUsageIntent(ctx, sqlc.RecordPilotUsageIntentParams{AccountID: s.actor, UsageIntent: intent})
}
