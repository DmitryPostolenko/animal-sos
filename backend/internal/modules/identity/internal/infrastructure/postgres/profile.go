package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Profile(ctx context.Context, digest []byte, at time.Time) (*application.Profile, error) {
	row, err := s.q.ReadIdentityProfile(ctx, sqlc.ReadIdentityProfileParams{AccessDigest: digest, Now: stamp(at)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result := profile(row)
	return &result, nil
}

func (s Store) UpdateProfile(ctx context.Context, id value.ID, patch application.ProfilePatch) (application.Profile, error) {
	row, err := s.q.UpdateIdentityProfile(ctx, sqlc.UpdateIdentityProfileParams{
		ID: pgtype.UUID(id), DisplayName: text(patch.DisplayName), Locale: text(patch.Locale),
	})
	if err != nil {
		return application.Profile{}, err
	}
	return profile(sqlc.ReadIdentityProfileRow(row)), nil
}

func text(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func profile(r sqlc.ReadIdentityProfileRow) application.Profile {
	result := application.Profile{ID: r.ID.String(), Locale: r.Locale, Status: r.Status, Roles: []string{"user"}, HasResponderProfile: r.HasResponderProfile}
	if r.DisplayName.Valid {
		result.DisplayName = &r.DisplayName.String
	}
	if r.UsageIntent.Valid {
		result.UsageIntent = &r.UsageIntent.String
	}
	if r.IsResponder {
		result.Roles = append(result.Roles, "responder")
	}
	return result
}
