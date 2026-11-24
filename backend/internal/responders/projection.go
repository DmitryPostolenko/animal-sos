package responders

import (
	"context"
	"crypto/rand"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type proposedArea struct {
	ID      pgtype.UUID `json:"id"`
	Center  geo.Point   `json:"area_center"`
	RadiusM int32       `json:"radius_m"`
}

type responderProfile struct {
	ID                    pgtype.UUID   `json:"id"`
	VerificationStatus    string        `json:"verification_status"`
	DisplayName           *string       `json:"display_name"`
	OrganizationName      pgtype.Text   `json:"organization_name"`
	Contact               *contact      `json:"verification_contact"`
	RegionID              pgtype.UUID   `json:"region_id"`
	AreaCenter            *geo.Point    `json:"area_center"`
	RadiusM               pgtype.Int4   `json:"radius_m"`
	AnimalTypes           []string      `json:"animal_types"`
	RequestedCapabilities []string      `json:"requested_capabilities"`
	ApprovedCapabilities  []string      `json:"approved_capabilities"`
	Availability          string        `json:"availability"`
	Preferences           preferences   `json:"notification_preferences"`
	RequestedArea         *proposedArea `json:"requested_area"`
}

func ownProfile(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (responderProfile, error) {
	row, err := q.ReadResponderProfile(ctx, actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return responderProfile{
			ID: actor, VerificationStatus: "not_applied", Availability: "paused",
			AnimalTypes: []string{}, RequestedCapabilities: []string{}, ApprovedCapabilities: []string{},
			Preferences: preferences{NewCasePush: new(false)},
		}, nil
	}
	if err != nil {
		return responderProfile{}, err
	}
	result := responderProfile{
		ID: actor, VerificationStatus: row.VerificationStatus, DisplayName: &row.DisplayName,
		OrganizationName: row.OrganizationName,
		Contact:          &contact{Type: row.VerificationContactType, Value: row.VerificationContactValue},
		RegionID:         row.RegionID, RadiusM: row.RadiusM, AnimalTypes: row.AnimalTypes,
		RequestedCapabilities: row.RequestedCapabilities, ApprovedCapabilities: row.ApprovedCapabilities,
		Availability: row.Availability, Preferences: preferences{NewCasePush: &row.NewCasePush},
	}
	if row.RadiusM.Valid {
		result.AreaCenter = &geo.Point{Lat: row.AreaLat, Lon: row.AreaLon}
	}
	if row.RequestedAreaID.Valid {
		result.RequestedArea = &proposedArea{
			ID: row.RequestedAreaID, Center: geo.Point{Lat: row.RequestedLat, Lon: row.RequestedLon},
			RadiusM: row.RequestedRadiusM.Int32,
		}
	}
	return result, nil
}

func newRequestID() string {
	var id pgtype.UUID
	rand.Read(id.Bytes[:])
	id.Bytes[6] = id.Bytes[6]&0x0f | 0x40
	id.Bytes[8] = id.Bytes[8]&0x3f | 0x80
	id.Valid = true
	return id.String()
}
