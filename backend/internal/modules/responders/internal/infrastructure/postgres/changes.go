package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Submit(ctx context.Context, actor value.ID, in command.Submission) error {
	return s.q.SubmitResponderApplication(ctx, sqlc.SubmitResponderApplicationParams{
		UserID: pgtype.UUID(actor), RegionID: pgtype.UUID(in.RegionID), DisplayName: optionalText(&in.DisplayName),
		OrganizationName: optionalText(in.OrganizationName),
		ContactType:      optionalText(&in.Contact.Type), ContactValue: optionalText(&in.Contact.Value),
		AnimalTypes: in.AnimalTypes, Capabilities: in.Capabilities,
		Availability: in.Availability,
		Lon:          in.AreaCenter.Lon, Lat: in.AreaCenter.Lat,
		RadiusM: pgtype.Int4{Int32: in.RadiusM, Valid: true},
	})
}

func (s Store) Update(ctx context.Context, actor value.ID, in command.Patch) error {
	input := sqlc.UpdateResponderPreferencesParams{UserID: pgtype.UUID(actor), Availability: optionalText(in.Availability)}
	if in.AreaCenter != nil {
		input.Lon = pgtype.Float8{Float64: in.AreaCenter.Lon, Valid: true}
		input.Lat = pgtype.Float8{Float64: in.AreaCenter.Lat, Valid: true}
		input.RadiusM = pgtype.Int4{Int32: *in.RadiusM, Valid: true}
	}
	if in.Preferences != nil {
		input.NewCasePush = pgtype.Bool{Bool: *in.Preferences.NewCasePush, Valid: true}
	}
	return s.q.UpdateResponderPreferences(ctx, input)
}

func (s Store) Enroll(ctx context.Context, actor value.ID, in command.Onboarding) error {
	return s.q.EnrollOrdinaryResponder(ctx, sqlc.EnrollOrdinaryResponderParams{
		UserID: pgtype.UUID(actor), RegionID: pgtype.UUID(in.RegionID), Lon: in.AreaCenter.Lon, Lat: in.AreaCenter.Lat,
		RadiusM: pgtype.Int4{Int32: *in.RadiusM, Valid: true}, Availability: *in.Availability,
	})
}

func (s Store) Intent(ctx context.Context, actor value.ID, intent string) error {
	return s.q.RecordPilotUsageIntent(ctx, sqlc.RecordPilotUsageIntentParams{AccountID: pgtype.UUID(actor), UsageIntent: intent})
}

func optionalText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}
