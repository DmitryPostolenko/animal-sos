package admin

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrBootstrapEmail      = errors.New("an explicit valid owner email is required")
	ErrBootstrapAccount    = errors.New("an active account for the owner email is required")
	ErrBootstrapAlreadyRun = errors.New("staff bootstrap is already complete")
)

func lockStaffRoleChanges(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('animal-sos:staff-role-changes', 0))")
	return err
}

// Bootstrap grants the first global role to an existing active account.
func Bootstrap(ctx context.Context, db *pgxpool.Pool, address string) error {
	email, ok := identity.NormalizeEmail(address)
	if !ok {
		return ErrBootstrapEmail
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockStaffRoleChanges(ctx, tx); err != nil {
		return err
	}

	var alreadyRun bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM public.staff_bootstrap)
		    OR EXISTS (SELECT 1 FROM public.staff_grants WHERE role = 'admin')`).Scan(&alreadyRun); err != nil {
		return err
	}
	if alreadyRun {
		return ErrBootstrapAlreadyRun
	}

	var accountID pgtype.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM public.identity_accounts
		WHERE email = $1 AND status = 'active'
		FOR UPDATE`, email).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBootstrapAccount
	}
	if err != nil {
		return err
	}

	var grantID pgtype.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO public.staff_grants (account_id, role)
		VALUES ($1, 'admin') RETURNING id`, accountID).Scan(&grantID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO public.staff_bootstrap DEFAULT VALUES"); err != nil {
		return err
	}
	if err := insertAudit(ctx, tx, auditEntry{
		Action: "grant_role", TargetType: "staff_grant", TargetID: grantID, Reason: "Initial administrator bootstrap",
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
