package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func LockRoleAccount(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT status FROM public.identity_accounts WHERE id = $1 FOR UPDATE", userID)
}

func CheckRoleRegion(ctx context.Context, tx pgx.Tx, regionID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT id FROM public.service_regions WHERE id = $1 FOR KEY SHARE", regionID)
}

func ExpireRoleRequest(ctx context.Context, tx pgx.Tx, actorID pgtype.UUID, action string, keyDigest []byte) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
		DELETE FROM public.staff_role_requests
		WHERE actor_id = $1 AND action = $2 AND key_digest = $3 AND expires_at <= statement_timestamp()`, actorID, action, keyDigest)
}

func RoleRequest(ctx context.Context, tx pgx.Tx, actorID pgtype.UUID, action string, keyDigest []byte) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT command_digest, grant_id FROM public.staff_role_requests
		WHERE actor_id = $1 AND action = $2 AND key_digest = $3`, actorID, action, keyDigest)
}

type SaveRoleRequestParams struct {
	ActorID       pgtype.UUID
	Action        string
	KeyDigest     []byte
	CommandDigest []byte
	ID            pgtype.UUID
}

func SaveRoleRequest(ctx context.Context, tx pgx.Tx, p SaveRoleRequestParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
		INSERT INTO public.staff_role_requests (actor_id, action, key_digest, command_digest, grant_id)
		VALUES ($1, $2, $3, $4, $5)`, p.ActorID, p.Action, p.KeyDigest, p.CommandDigest, p.ID)
}

func ReadRole(ctx context.Context, tx pgx.Tx, grantID pgtype.UUID, userID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT id, account_id, role, region_id, assigned_at, revoked_at FROM public.staff_grants
		WHERE id = $1 AND account_id = $2`, grantID, userID)
}

func CreateRole(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, role string, regionID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
		INSERT INTO public.staff_grants (account_id, role, region_id)
		SELECT $1, $2, $3
		WHERE (SELECT count(*) FROM public.staff_grants WHERE account_id = $1 AND revoked_at IS NULL) < 100
		ON CONFLICT DO NOTHING
		RETURNING id, account_id, role, region_id, assigned_at, revoked_at`, userID, role, regionID)
}

func LockOtherAdmins(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
			SELECT account.id
			FROM public.staff_grants AS staff_grant
			JOIN public.identity_accounts AS account ON account.id = staff_grant.account_id
			WHERE staff_grant.role = 'admin' AND staff_grant.revoked_at IS NULL AND account.status = 'active' AND account.id <> $1
			LIMIT 1 FOR SHARE OF account`, userID)
}

func RevokeRole(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "UPDATE public.staff_grants SET revoked_at = statement_timestamp() WHERE id = $1", id)
}

func RevokeSessions(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
		UPDATE public.staff_sessions SET revoked_at = statement_timestamp(), step_up_until = NULL
		WHERE account_id = $1 AND revoked_at IS NULL`, userID)
}

func ClearPendingSessions(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "DELETE FROM public.staff_pending WHERE account_id = $1", userID)
}
