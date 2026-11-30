package responders

import (
	"context"
	"errors"
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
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

func (s *service) onboard(c *gin.Context) {
	raw, key, ok := readCommand(c)
	command, valid := readPilotOnboarding(raw)
	if !ok || !valid {
		writeProblem(c, invalidInput)
		return
	}
	s.profile(c, http.StatusOK, s.replayable("pilot_onboarding", key, command, command.apply))
}

func (command pilotOnboarding) apply(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) error {
	current, err := q.LockResponderProfileStatus(ctx, actor)
	hasProfile := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	switch {
	case command.Intent == "request_help":
		if hasProfile {
			paused := "paused"
			if err := q.UpdateResponderPreferences(ctx, sqlc.UpdateResponderPreferencesParams{
				UserID: actor, Availability: optionalText(&paused),
			}); err != nil {
				return err
			}
		}
	case !hasProfile:
		if command.AreaCenter == nil {
			return invalidInput
		}
		if err := validateArea(ctx, q, command.RegionID, *command.AreaCenter, *command.RadiusM); err != nil {
			return err
		}
		if err := q.EnrollOrdinaryResponder(ctx, sqlc.EnrollOrdinaryResponderParams{
			UserID: actor, RegionID: command.RegionID, Lon: command.AreaCenter.Lon, Lat: command.AreaCenter.Lat,
			RadiusM: pgtype.Int4{Int32: *command.RadiusM, Valid: true}, Availability: *command.Availability,
		}); err != nil {
			return err
		}
	case command.AreaCenter != nil:
		// Enrollment never replaces a current or staff-reviewed service area.
		return applicationConflict
	case command.Availability != nil && current.VerificationStatus != "suspended":
		if err := q.UpdateResponderPreferences(ctx, sqlc.UpdateResponderPreferencesParams{
			UserID: actor, Availability: optionalText(command.Availability),
		}); err != nil {
			return err
		}
	}
	return q.RecordPilotUsageIntent(ctx, sqlc.RecordPilotUsageIntentParams{AccountID: actor, UsageIntent: command.Intent})
}
