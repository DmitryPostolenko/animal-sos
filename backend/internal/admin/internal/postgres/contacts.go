package postgres

import (
	"context"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	contactIsCurrent    = "(verified_at <= statement_timestamp() AND expires_at > statement_timestamp())"
	staffContactColumns = `
		id, region_id, category, capabilities, organization_name, name, phone, url, hours,
		verified_at, expires_at, CASE WHEN ` + contactIsCurrent + ` THEN 'current' ELSE 'expired' END,
		is_demo, removed_at IS NOT NULL`
)

type ContactPageParams struct {
	GlobalScope bool
	Regions     []pgtype.UUID
	RegionID    pgtype.UUID
	Category    string
	Status      string
	After       pgtype.UUID
	Limit       int
}

func ContactPage(ctx context.Context, tx pgx.Tx, p ContactPageParams) (pgx.Rows, error) {
	return tx.Query(ctx, `
		SELECT `+staffContactColumns+` FROM public.regional_contacts
		WHERE removed_at IS NULL
		  AND ($1::boolean OR region_id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR region_id = $3)
		  AND ($4::text = '' OR category = $4)
		  AND ($5::text = '' OR `+contactIsCurrent+` = ($5 = 'current'))
		  AND ($6::uuid IS NULL OR id > $6)
		ORDER BY id LIMIT $7`, p.GlobalScope, p.Regions, p.RegionID, p.Category, p.Status, p.After, p.Limit)
}

func CheckContactRegion(ctx context.Context, tx pgx.Tx, region pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT id FROM public.service_regions WHERE id = $1 FOR KEY SHARE", region)
}

func LockContact(ctx context.Context, tx pgx.Tx, id pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT `+staffContactColumns+` FROM public.regional_contacts
		WHERE id = $1 AND ($2::boolean OR region_id = ANY($3::uuid[])) FOR UPDATE`, id, globalScope, regions)
}

func ContactTime(ctx context.Context, tx pgx.Tx) pgx.Row {
	return tx.QueryRow(ctx, "SELECT clock_timestamp()")
}

type InsertContactParams struct {
	RegionID         pgtype.UUID
	Category         string
	Capabilities     []string
	OrganizationName *string
	IndividualName   *string
	Phone            *string
	URL              *string
	Hours            geo.Hours
	VerifiedAt       time.Time
	ExpiresAt        time.Time
	IsDemo           bool
}

func InsertContact(ctx context.Context, tx pgx.Tx, p InsertContactParams) pgx.Row {
	return tx.QueryRow(ctx, `
			INSERT INTO public.regional_contacts
				(region_id, category, capabilities, organization_name, name, phone, url, hours, verified_at, expires_at, is_demo)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING `+staffContactColumns, p.RegionID, p.Category, p.Capabilities, p.OrganizationName, p.IndividualName, p.Phone, p.URL, p.Hours, p.VerifiedAt, p.ExpiresAt, p.IsDemo)
}

type UpdateContactParams struct {
	ID               pgtype.UUID
	Category         string
	Capabilities     []string
	OrganizationName *string
	IndividualName   *string
	Phone            *string
	URL              *string
	Hours            geo.Hours
	VerifiedAt       time.Time
	ExpiresAt        time.Time
	IsDemo           bool
}

func UpdateContact(ctx context.Context, tx pgx.Tx, p UpdateContactParams) pgx.Row {
	return tx.QueryRow(ctx, `
		UPDATE public.regional_contacts
		SET category = $2, capabilities = $3, organization_name = $4, name = $5, phone = $6, url = $7,
			hours = $8, verified_at = $9, expires_at = $10, is_demo = $11
		WHERE id = $1 RETURNING `+staffContactColumns, p.ID, p.Category, p.Capabilities, p.OrganizationName, p.IndividualName, p.Phone, p.URL, p.Hours, p.VerifiedAt, p.ExpiresAt, p.IsDemo)
}

func RemoveContact(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
		UPDATE public.regional_contacts
		SET removed_at = statement_timestamp(), name = NULL, organization_name = NULL, phone = NULL, url = NULL,
			capabilities = '{}'::text[], hours = '[]'::jsonb
		WHERE id = $1`, id)
}
