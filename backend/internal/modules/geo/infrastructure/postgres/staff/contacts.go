package staff

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	contactIsCurrent    = "(verified_at <= statement_timestamp() AND expires_at > statement_timestamp())"
	staffContactColumns = `
		id, region_id, category, capabilities, organization_name, name, phone, url, hours,
		verified_at, expires_at, CASE WHEN ` + contactIsCurrent + ` THEN 'current' ELSE 'expired' END,
		is_demo, removed_at IS NOT NULL`
)

func (s Store) ContactPage(ctx context.Context, p contract.StaffContactPageParams) ([]contract.StaffContact, error) {
	rows, err := s.tx.Query(ctx, `
		SELECT `+staffContactColumns+` FROM public.regional_contacts
		WHERE removed_at IS NULL
		  AND ($1::boolean OR region_id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR region_id = $3)
		  AND ($4::text = '' OR category = $4)
		  AND ($5::text = '' OR `+contactIsCurrent+` = ($5 = 'current'))
		  AND ($6::uuid IS NULL OR id > $6)
		ORDER BY id LIMIT $7`, p.GlobalScope, dbtx.UUIDs(p.Regions), pgtype.UUID(p.RegionID), p.Category, p.Status, pgtype.UUID(p.After), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]contract.StaffContact{}, rows, func(row pgx.CollectableRow) (contract.StaffContact, error) {
		v, err := scanStaffContact(row)
		return v.StaffContact, err
	})
}

func (s Store) CheckContactRegion(ctx context.Context, region value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, "SELECT id FROM public.service_regions WHERE id = $1 FOR KEY SHARE", pgtype.UUID(region))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) LockContact(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (contract.ContactRecord, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT `+staffContactColumns+` FROM public.regional_contacts
		WHERE id = $1 AND ($2::boolean OR region_id = ANY($3::uuid[])) FOR UPDATE`, pgtype.UUID(id), globalScope, dbtx.UUIDs(regions))
	return scanStaffContact(row)
}

func (s Store) ContactTime(ctx context.Context) (time.Time, error) {
	row := s.tx.QueryRow(ctx, "SELECT clock_timestamp()")
	var out time.Time
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) InsertContact(ctx context.Context, p domain.RegionalContact) (contract.ContactRecord, error) {
	row := s.tx.QueryRow(ctx, `
			INSERT INTO public.regional_contacts
				(region_id, category, capabilities, organization_name, name, phone, url, hours, verified_at, expires_at, is_demo)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING `+staffContactColumns, pgtype.UUID(p.RegionID), p.Details.Category, p.Details.Capabilities, p.Details.OrganizationName, p.Details.IndividualName, p.Details.Phone, p.Details.URL, storedContactHours(p.Details.Hours), p.Verification.VerifiedAt, p.Verification.ExpiresAt, p.IsDemo)
	return scanStaffContact(row)
}

func (s Store) UpdateContact(ctx context.Context, p domain.RegionalContact) (contract.ContactRecord, error) {
	row := s.tx.QueryRow(ctx, `
		UPDATE public.regional_contacts
		SET category = $2, capabilities = $3, organization_name = $4, name = $5, phone = $6, url = $7,
			hours = $8, verified_at = $9, expires_at = $10, is_demo = $11
		WHERE id = $1 RETURNING `+staffContactColumns, pgtype.UUID(p.ID), p.Details.Category, p.Details.Capabilities, p.Details.OrganizationName, p.Details.IndividualName, p.Details.Phone, p.Details.URL, storedContactHours(p.Details.Hours), p.Verification.VerifiedAt, p.Verification.ExpiresAt, p.IsDemo)
	return scanStaffContact(row)
}

func (s Store) RemoveContact(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, `
		UPDATE public.regional_contacts
		SET removed_at = statement_timestamp(), name = NULL, organization_name = NULL, phone = NULL, url = NULL,
			capabilities = '{}'::text[], hours = '[]'::jsonb
		WHERE id = $1`, pgtype.UUID(id))
	return err
}

func scanStaffContact(row pgx.Row) (contract.ContactRecord, error) {
	var contact contract.ContactRecord
	err := row.Scan((*pgtype.UUID)(&contact.ID), (*pgtype.UUID)(&contact.RegionID), &contact.Category, &contact.Capabilities, &contact.OrganizationName,
		&contact.IndividualName, &contact.Phone, &contact.URL, &contact.Hours, &contact.VerifiedAt, &contact.ExpiresAt,
		&contact.VerificationStatus, &contact.IsDemo, &contact.Removed)
	if errors.Is(err, pgx.ErrNoRows) {
		return contact, value.ErrMissing
	}
	if err != nil {
		return contact, err
	}
	if contact.IndividualName != nil {
		contact.Name = *contact.IndividualName
	} else if contact.OrganizationName != nil {
		contact.Name = *contact.OrganizationName
	}
	contact.VerifiedAt = contact.VerifiedAt.UTC()
	contact.ExpiresAt = contact.ExpiresAt.UTC()
	return contact, nil
}

func storedContactHours(intervals []domain.ContactInterval) contract.Hours {
	if intervals == nil {
		return nil
	}
	hours := make(contract.Hours, len(intervals))
	for i, interval := range intervals {
		hours[i] = contract.Interval(interval)
	}
	return hours
}
