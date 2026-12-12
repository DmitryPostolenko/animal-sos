package staff

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) LockModerationAccount(ctx context.Context, id value.ID) (contract.StaffLockModerationAccountResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT id,status,display_name,nullif(locale,''),created_at
		FROM public.identity_accounts WHERE id=$1 FOR NO KEY UPDATE`, pgtype.UUID(id))
	var out contract.StaffLockModerationAccountResult
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.Status, &out.DisplayName, &out.Locale, &out.CreatedAt)
	return out, dbtx.Result(err)
}

func (s Store) AccountRegion(ctx context.Context, id value.ID, operational bool, globalScope bool, regions []value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `SELECT region_id FROM (
		SELECT c.region_id FROM public.cases c
		WHERE (c.closed_at IS NULL OR (NOT $2::boolean AND c.closed_at>clock_timestamp()-interval '90 days'))
			AND (c.author_id=$1 OR EXISTS (
				SELECT 1 FROM public.case_assignments x WHERE x.case_id=c.id AND x.responder_id=$1 AND x.ended_at IS NULL))
		UNION
		SELECT region_id FROM public.reports WHERE target_type='user' AND target_id=$1
			AND (NOT $2::boolean OR status='pending_review')
		UNION
		SELECT suspension_region_id FROM public.identity_accounts
		WHERE id=$1 AND status='suspended' AND suspension_region_id IS NOT NULL AND NOT $2::boolean
	) related WHERE ($3::boolean OR region_id=ANY($4::uuid[])) ORDER BY region_id LIMIT 1`, pgtype.UUID(id), operational, globalScope, dbtx.UUIDs(regions))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) ContactEmail(ctx context.Context, id value.ID) (string, error) {
	row := s.tx.QueryRow(ctx, `SELECT email FROM public.identity_accounts
			WHERE id=$1 AND status IN ('active','suspended')
			AND EXISTS (SELECT 1 FROM public.identity_document_acceptances a WHERE a.account_id=$1)`, pgtype.UUID(id))
	var out string
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) BlockPage(ctx context.Context, p contract.StaffBlockPageParams) ([]contract.StaffBlock, error) {
	rows, err := s.tx.Query(ctx, `SELECT b.id,b.blocker_id,b.blocked_user_id,b.created_at
			FROM public.user_blocks b WHERE $1 IN (b.blocker_id,b.blocked_user_id)
			AND ($2::uuid IS NULL OR b.id>$2)
			AND ($3::boolean OR EXISTS (
				SELECT 1 FROM public.cases c JOIN public.case_assignments a ON a.case_id=c.id
				WHERE c.region_id=ANY($4::uuid[])
				AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')
				AND ((c.author_id=b.blocker_id AND a.responder_id=b.blocked_user_id)
					OR (c.author_id=b.blocked_user_id AND a.responder_id=b.blocker_id))
			) OR EXISTS (
				SELECT 1 FROM public.reports r WHERE r.region_id=ANY($4::uuid[])
				AND r.target_type='user'
				AND ((r.reporter_id=b.blocker_id AND r.target_id=b.blocked_user_id)
					OR (r.reporter_id=b.blocked_user_id AND r.target_id=b.blocker_id))
			)) ORDER BY b.id LIMIT $5`, pgtype.UUID(p.ID), pgtype.UUID(p.Position), p.GlobalScope, dbtx.UUIDs(p.Regions), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (contract.StaffBlock, error) {
		var out contract.StaffBlock
		err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.Blocker), (*pgtype.UUID)(&out.Blocked), &out.CreatedAt)
		return out, err
	})
}

func (s Store) ChangeUserStatus(ctx context.Context, id value.ID, status string, region value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.identity_accounts SET status=$2,
				suspension_region_id=CASE WHEN $2='suspended' THEN $3::uuid END WHERE id=$1`, pgtype.UUID(id), status, pgtype.UUID(region))
	return err
}

func (s Store) CheckStaffGrants(ctx context.Context, id value.ID) (contract.StaffCheckStaffGrantsResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM public.staff_grants WHERE account_id=$1 AND revoked_at IS NULL),
		EXISTS (SELECT 1 FROM public.staff_grants WHERE account_id=$1 AND revoked_at IS NULL AND role='admin'),
		EXISTS (SELECT 1 FROM public.staff_grants g JOIN public.identity_accounts a ON a.id=g.account_id
			WHERE g.account_id<>$1 AND g.revoked_at IS NULL AND g.role='admin' AND a.status='active')`, pgtype.UUID(id))
	var out contract.StaffCheckStaffGrantsResult
	err := row.Scan(&out.Staff, &out.AdminTarget, &out.OtherActiveAdmin)
	return out, dbtx.Result(err)
}

func (s Store) CoordinatedCases(ctx context.Context, target value.ID) ([]contract.ModerationHandoff, error) {
	rows, err := s.tx.Query(ctx, `SELECT c.id,c.region_id,c.version FROM public.cases c
		WHERE c.closed_at IS NULL AND (c.author_id=$1 OR EXISTS (
			SELECT 1 FROM public.case_assignments a WHERE a.case_id=c.id AND a.ended_at IS NULL AND a.responder_id=$1))
		ORDER BY c.id FOR UPDATE OF c`, pgtype.UUID(target))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (contract.ModerationHandoff, error) {
		var out contract.ModerationHandoff
		err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.RegionID), &out.Version)
		return out, err
	})
}

func (s Store) FindNotice(ctx context.Context, notice value.ID, id value.ID) (*time.Time, error) {
	row := s.tx.QueryRow(ctx, "SELECT created_at FROM public.moderation_notices WHERE id=$1 AND recipient_id=$2", pgtype.UUID(notice), pgtype.UUID(id))
	var out *time.Time
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) InsertNotice(ctx context.Context, id value.ID, key string) (contract.StaffInsertNoticeResult, error) {
	row := s.tx.QueryRow(ctx, `INSERT INTO public.moderation_notices (recipient_id,message_key) VALUES($1,$2)
			RETURNING id,created_at`, pgtype.UUID(id), key)
	var out contract.StaffInsertNoticeResult
	err := row.Scan((*pgtype.UUID)(&out.Notice), &out.At)
	return out, dbtx.Result(err)
}
