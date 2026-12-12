package geo

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo/internal/application"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Service struct {
	db              sqlc.DBTX
	queries         *sqlc.Queries
	account         identity.ActiveAccount
	cursorKey       [32]byte
	provider        Geocoder
	providerTimeout time.Duration
}

func New(db sqlc.DBTX, account identity.ActiveAccount, cursorKey [32]byte, provider Geocoder) *Service {
	return &Service{db: db, queries: sqlc.New(db), account: account, cursorKey: cursorKey, provider: provider, providerTimeout: 1500 * time.Millisecond}
}

func (s *Service) resolve(ctx context.Context, point Point, region pgtype.UUID) (pgtype.UUID, error) {
	return ResolveRegion(ctx, s.db, point, region)
}

func (s *Service) suggestions(region pgtype.UUID) application.Suggestions {
	return application.Suggestions{Provider: s.provider, Timeout: s.providerTimeout, Covers: func(ctx context.Context, point Point) (bool, error) {
		_, err := s.resolve(ctx, point, region)
		if errors.Is(err, ErrOutsideCoverage) {
			return false, nil
		}
		return err == nil, err
	}}
}

func (s *Service) searchRegion(ctx context.Context, account, region pgtype.UUID, query, locale string) ([]Result, error) {
	bounds, err := s.queries.GetEnabledRegionBounds(ctx, region)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOutsideCoverage
	}
	if err != nil {
		return nil, err
	}
	if err = s.takeGeocodeSlot(ctx, account); err != nil {
		return nil, err
	}
	return s.suggestions(region).Search(ctx, query, locale, Bounds(bounds))
}

func (s *Service) reverseRegion(ctx context.Context, account, region pgtype.UUID, point Point, locale string) (*Result, error) {
	if _, err := s.resolve(ctx, point, region); err != nil {
		return nil, err
	}
	if err := s.takeGeocodeSlot(ctx, account); err != nil {
		return nil, err
	}
	return s.suggestions(region).Reverse(ctx, point, locale)
}

func (s *Service) takeGeocodeSlot(ctx context.Context, account pgtype.UUID) error {
	if s.provider == nil {
		return application.ErrUnavailable
	}
	_, err := s.queries.TakeGeocodingSlot(ctx, account)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ErrRateLimited
	}
	return err
}

func requestedRegion(fields map[string]json.RawMessage, required bool) (pgtype.UUID, bool) {
	var id pgtype.UUID
	raw, supplied := fields["region_id"]
	if !supplied {
		return id, !required
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return id, false
	}
	return parseUUID(value)
}

func geocodeInput(fields map[string]json.RawMessage) (pgtype.UUID, string, bool) {
	region, valid := requestedRegion(fields, true)
	var locale string
	valid = valid && json.Unmarshal(fields["locale"], &locale) == nil && ValidLocale(locale)
	return region, locale, valid
}
