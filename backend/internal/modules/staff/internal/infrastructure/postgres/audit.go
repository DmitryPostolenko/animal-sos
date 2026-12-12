package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) RecordAudit(ctx context.Context, p application.RecordAuditParams) error {
	_, err := s.tx.Exec(ctx, `
		INSERT INTO public.staff_audit_events (actor_id, action, target_type, target_id, region_id, reason)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))`, pgtype.UUID(p.ActorID), p.Action, p.TargetType, pgtype.UUID(p.TargetID), pgtype.UUID(p.RegionID), p.Reason)
	return err
}

func (s Store) AuditPage(ctx context.Context, p application.AuditPageParams) ([]application.AuditEvent, error) {
	rows, err := s.tx.Query(ctx, `
		SELECT id, actor_id, action, target_type, target_id, region_id, reason, request_id, created_at
		FROM public.staff_audit_events
		WHERE ($1::boolean OR region_id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR region_id = $3)
		  AND ($4::uuid IS NULL OR actor_id = $4)
		  AND ($5::text = '' OR action = $5)
		  AND ($6::text = '' OR target_type = $6)
		  AND ($7::uuid IS NULL OR target_id = $7)
		  AND ($8::timestamptz IS NULL OR (created_at, id) < ($8, $9::uuid))
		ORDER BY created_at DESC, id DESC
		LIMIT $10`, p.GlobalScope, dbtx.UUIDs(p.Regions), pgtype.UUID(p.RegionID), pgtype.UUID(p.ActorID), p.Action, p.TargetType, pgtype.UUID(p.TargetID), p.CreatedAt, pgtype.UUID(p.ID), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]application.AuditEvent{}, rows, func(row pgx.CollectableRow) (application.AuditEvent, error) {
		var out application.AuditEvent
		err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.ActorID), &out.Action, &out.TargetType, (*pgtype.UUID)(&out.TargetID), (*pgtype.UUID)(&out.RegionID), &out.Reason, (*pgtype.UUID)(&out.RequestID), &out.CreatedAt)
		return out, err
	})
}
