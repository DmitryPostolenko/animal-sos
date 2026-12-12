package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) LockRoleAccount(ctx context.Context, userID value.ID) (string, error) {
	row := s.tx.QueryRow(ctx, "SELECT status FROM public.identity_accounts WHERE id = $1 FOR UPDATE", pgtype.UUID(userID))
	var out string
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) CheckRoleRegion(ctx context.Context, regionID value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, "SELECT id FROM public.service_regions WHERE id = $1 FOR KEY SHARE", pgtype.UUID(regionID))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) ExpireRoleRequest(ctx context.Context, actorID value.ID, action string, keyDigest []byte) error {
	_, err := s.tx.Exec(ctx, `
		DELETE FROM public.staff_role_requests
		WHERE actor_id = $1 AND action = $2 AND key_digest = $3 AND expires_at <= statement_timestamp()`, pgtype.UUID(actorID), action, keyDigest)
	return err
}

func (s Store) RoleRequest(ctx context.Context, actorID value.ID, action string, keyDigest []byte) (application.RoleRequestResult, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT command_digest, grant_id FROM public.staff_role_requests
		WHERE actor_id = $1 AND action = $2 AND key_digest = $3`, pgtype.UUID(actorID), action, keyDigest)
	var out application.RoleRequestResult
	err := row.Scan(&out.RecordedDigest, (*pgtype.UUID)(&out.ResultID))
	return out, dbtx.Result(err)
}

func (s Store) SaveRoleRequest(ctx context.Context, p application.SaveRoleRequestParams) error {
	_, err := s.tx.Exec(ctx, `
		INSERT INTO public.staff_role_requests (actor_id, action, key_digest, command_digest, grant_id)
		VALUES ($1, $2, $3, $4, $5)`, pgtype.UUID(p.ActorID), p.Action, p.KeyDigest, p.CommandDigest, pgtype.UUID(p.ID))
	return err
}

func (s Store) ReadRole(ctx context.Context, grantID value.ID, userID value.ID) (application.RoleGrant, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT id, account_id, role, region_id, assigned_at, revoked_at FROM public.staff_grants
		WHERE id = $1 AND account_id = $2`, pgtype.UUID(grantID), pgtype.UUID(userID))
	var out application.RoleGrant
	err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.UserID), &out.Role, (*pgtype.UUID)(&out.RegionID), &out.AssignedAt, &out.RevokedAt)
	return out, dbtx.Result(err)
}

func (s Store) CreateRole(ctx context.Context, userID value.ID, role string, regionID value.ID) (application.RoleGrant, error) {
	row := s.tx.QueryRow(ctx, `
		INSERT INTO public.staff_grants (account_id, role, region_id)
		SELECT $1, $2, $3
		WHERE (SELECT count(*) FROM public.staff_grants WHERE account_id = $1 AND revoked_at IS NULL) < 100
		ON CONFLICT DO NOTHING
		RETURNING id, account_id, role, region_id, assigned_at, revoked_at`, pgtype.UUID(userID), role, pgtype.UUID(regionID))
	var out application.RoleGrant
	err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.UserID), &out.Role, (*pgtype.UUID)(&out.RegionID), &out.AssignedAt, &out.RevokedAt)
	return out, dbtx.Result(err)
}

func (s Store) LockOtherAdmins(ctx context.Context, userID value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `
			SELECT account.id
			FROM public.staff_grants AS staff_grant
			JOIN public.identity_accounts AS account ON account.id = staff_grant.account_id
			WHERE staff_grant.role = 'admin' AND staff_grant.revoked_at IS NULL AND account.status = 'active' AND account.id <> $1
			LIMIT 1 FOR SHARE OF account`, pgtype.UUID(userID))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) RevokeRole(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, "UPDATE public.staff_grants SET revoked_at = statement_timestamp() WHERE id = $1", pgtype.UUID(id))
	return err
}

func (s Store) RevokeSessions(ctx context.Context, userID value.ID) error {
	_, err := s.tx.Exec(ctx, `
		UPDATE public.staff_sessions SET revoked_at = statement_timestamp(), step_up_until = NULL
		WHERE account_id = $1 AND revoked_at IS NULL`, pgtype.UUID(userID))
	return err
}

func (s Store) ClearPendingSessions(ctx context.Context, userID value.ID) error {
	_, err := s.tx.Exec(ctx, "DELETE FROM public.staff_pending WHERE account_id = $1", pgtype.UUID(userID))
	return err
}
