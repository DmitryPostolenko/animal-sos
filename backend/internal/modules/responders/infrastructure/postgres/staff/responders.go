package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const responderSummaryColumns = `p.user_id, p.region_id, p.verification_status, p.requested_capabilities, p.updated_at`

const responderDetailColumns = responderSummaryColumns + `,
	p.display_name, p.organization_name,
	public.ST_Y(p.area_center::geometry), public.ST_X(p.area_center::geometry), p.radius_m,
	p.approved_capabilities, p.availability, p.requested_area_id,
	public.ST_Y(p.requested_area_center::geometry), public.ST_X(p.requested_area_center::geometry), p.requested_radius_m`

const scopedResponderProfile = `
	FROM public.responder_profiles p
	JOIN public.identity_accounts a ON a.id = p.user_id AND a.status = 'active'
	WHERE p.user_id = $1 AND ($2::boolean OR p.region_id = ANY($3::uuid[]))`

const scopedResponderApplication = scopedResponderProfile + ` AND p.verification_status <> 'not_applied'`

func (s Store) ResponderPage(ctx context.Context, p contract.StaffResponderPageParams) ([]contract.StaffResponderItem, error) {
	rows, err := s.tx.Query(ctx, `
		SELECT `+responderSummaryColumns+`, p.requested_area_id IS NOT NULL
		FROM public.responder_profiles p
		JOIN public.identity_accounts a ON a.id = p.user_id AND a.status = 'active'
		WHERE p.verification_status <> 'not_applied' AND ($1::boolean OR p.region_id = ANY($2::uuid[]))
			AND ($3::uuid IS NULL OR p.region_id = $3)
			AND ($4::text = '' OR p.verification_status = $4)
			AND ($5::boolean IS NULL OR (p.requested_area_id IS NOT NULL) = $5)
			AND ($6::uuid IS NULL OR p.user_id > $6)
		ORDER BY p.user_id LIMIT $7`, p.GlobalScope, dbtx.UUIDs(p.Regions), pgtype.UUID(p.RegionID), p.Status, p.AreaReviewPending, pgtype.UUID(p.After), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]contract.StaffResponderItem{}, rows, func(row pgx.CollectableRow) (contract.StaffResponderItem, error) {
		var out contract.StaffResponderItem

		err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.RegionID), &out.VerificationStatus, &out.RequestedCapabilities, &out.UpdatedAt, &out.AreaReviewPending)
		out.UpdatedAt = out.UpdatedAt.UTC()
		return out, err
	})
}

func (s Store) Responder(ctx context.Context, id value.ID, globalScope bool, regions []value.ID, lock bool) (contract.StaffResponderResult, error) {
	query := "SELECT " + responderDetailColumns + scopedResponderApplication
	if lock {
		query += " FOR UPDATE OF p"
	}
	row := s.tx.QueryRow(ctx, query, pgtype.UUID(id), globalScope, dbtx.UUIDs(regions))
	var out contract.StaffResponderResult
	err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.RegionID), &out.VerificationStatus, &out.RequestedCapabilities, &out.UpdatedAt, &out.DisplayName, &out.OrganizationName, &out.Lat, &out.Lon, &out.RadiusM, &out.ApprovedCapabilities, &out.Availability, (*pgtype.UUID)(&out.ProposalID), &out.ProposalLat, &out.ProposalLon, &out.ProposalRadius)
	return out, dbtx.Result(err)
}

func (s Store) LockApplicant(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, "SELECT a.id"+scopedResponderApplication+" FOR SHARE OF a NOWAIT", pgtype.UUID(id), globalScope, dbtx.UUIDs(regions))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) VerificationContact(ctx context.Context, id value.ID) (contract.StaffVerificationContactResult, error) {
	row := s.tx.QueryRow(ctx, `
				SELECT verification_contact_type, verification_contact_value FROM public.responder_profiles WHERE user_id = $1`, pgtype.UUID(id))
	var out contract.StaffVerificationContactResult
	err := row.Scan(&out.Type, &out.Value)
	return out, dbtx.Result(err)
}

func (s Store) LockCandidateAccount(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, "SELECT a.id"+scopedResponderProfile+" FOR SHARE OF a NOWAIT", pgtype.UUID(id), globalScope, dbtx.UUIDs(regions))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) LockCandidateProfile(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, "SELECT p.user_id"+scopedResponderProfile+" FOR UPDATE OF p", pgtype.UUID(id), globalScope, dbtx.UUIDs(regions))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}
