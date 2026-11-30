package identity

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

type profile struct {
	ID                  string   `json:"id"`
	DisplayName         *string  `json:"display_name"`
	Locale              string   `json:"locale"`
	Status              string   `json:"status"`
	Roles               []string `json:"roles"`
	UsageIntent         *string  `json:"usage_intent"`
	HasResponderProfile bool     `json:"has_responder_profile"`
}

type profilePatch struct {
	DisplayName pgtype.Text
	Locale      pgtype.Text
}

func makeProfile(id pgtype.UUID, name pgtype.Text, locale, status string, responder bool, intent pgtype.Text, hasResponderProfile bool) profile {
	result := profile{ID: id.String(), Locale: locale, Status: status, Roles: []string{"user"}}
	if name.Valid {
		result.DisplayName = &name.String
	}
	if intent.Valid {
		result.UsageIntent = &intent.String
	}
	result.HasResponderProfile = hasResponderProfile
	if responder {
		result.Roles = append(result.Roles, "responder")
	}
	return result
}

func (s *Service) readProfile(ctx context.Context, token string) (profile, error) {
	row, err := s.q.ReadIdentityProfile(ctx, sqlc.ReadIdentityProfileParams{AccessDigest: tokenDigest(token), Now: now()})
	if isMissing(err) {
		return profile{}, errAuthRequired
	}
	if err != nil {
		return profile{}, err
	}
	return makeProfile(row.ID, row.DisplayName, row.Locale, row.Status, row.IsResponder, row.UsageIntent, row.HasResponderProfile), nil
}

func (s *Service) updateProfile(ctx context.Context, token string, patch profilePatch) (profile, error) {
	var result profile
	err := s.transact(ctx, func(q *sqlc.Queries) error {
		accountID, _, err := activeAccess(ctx, q, token)
		if err != nil {
			return err
		}
		row, err := q.UpdateIdentityProfile(ctx, sqlc.UpdateIdentityProfileParams{
			ID: accountID, DisplayName: patch.DisplayName, Locale: patch.Locale,
		})
		if err != nil {
			return err
		}
		result = makeProfile(row.ID, row.DisplayName, row.Locale, row.Status, row.IsResponder, row.UsageIntent, row.HasResponderProfile)
		return nil
	})
	return result, err
}
