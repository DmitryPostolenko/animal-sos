package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) ListEnabledRegionIDs(ctx context.Context) ([]value.ID, error) {
	rows, err := s.q.ListEnabledRegionIDs(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]value.ID, len(rows))
	for i, id := range rows {
		ids[i] = value.ID(id)
	}
	return ids, nil
}

func (s Store) Regions(ctx context.Context, after value.ID, limit int) ([]query.Region, error) {
	rows, err := s.q.ListRegionalCoverage(ctx, sqlc.ListRegionalCoverageParams{AfterID: pgtype.UUID(after), PageSize: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]query.Region, 0, len(rows))
	for _, r := range rows {
		polygon, err := contract.PolygonFromGeoJSON([]byte(r.Polygon))
		if err != nil {
			return nil, err
		}
		out = append(out, query.Region{ID: value.ID(r.ID), Name: r.Name, Polygon: polygon, Enabled: r.Enabled,
			Timezone: r.Timezone, OperatorHours: r.OperatorHours, Locale: r.Locale})
	}
	return out, nil
}

func (s Store) Exists(ctx context.Context, id value.ID) (bool, error) {
	return s.q.RegionExists(ctx, pgtype.UUID(id))
}

func (s Store) Contacts(ctx context.Context, id, after value.ID, category, capability string, limit int) ([]query.Contact, error) {
	rows, err := s.q.ListPublishedContacts(ctx, sqlc.ListPublishedContactsParams{
		RegionID: pgtype.UUID(id), AfterID: pgtype.UUID(after), Category: category, Capability: capability, PageSize: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]query.Contact, 0, len(rows))
	for _, r := range rows {
		out = append(out, query.Contact{
			ID: value.ID(r.ID), RegionID: value.ID(r.RegionID), Category: r.Category, Capabilities: r.Capabilities,
			OrganizationName: text(r.OrganizationName), Name: r.Name, Phone: text(r.Phone), URL: text(r.Url), Hours: r.Hours,
			VerifiedAt: timestamp(r.VerifiedAt), ExpiresAt: timestamp(r.ExpiresAt), VerificationStatus: r.VerificationStatus,
		})
	}
	return out, nil
}

func text(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func timestamp(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
