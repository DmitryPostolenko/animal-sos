package admin

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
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
	_, err := postgres.LockRoleChanges(ctx, tx)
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
	if err := postgres.CheckBootstrap(ctx, tx).Scan(&alreadyRun); err != nil {
		return err
	}
	if alreadyRun {
		return ErrBootstrapAlreadyRun
	}

	var accountID pgtype.UUID
	err = postgres.FindOwner(ctx, tx, email).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBootstrapAccount
	}
	if err != nil {
		return err
	}

	var grantID pgtype.UUID
	if err := postgres.GrantOwner(ctx, tx, accountID).Scan(&grantID); err != nil {
		return err
	}
	if _, err := postgres.RecordBootstrap(ctx, tx); err != nil {
		return err
	}
	if err := insertAudit(ctx, tx, auditEntry{
		Action: "grant_role", TargetType: "staff_grant", TargetID: grantID, Reason: "Initial administrator bootstrap",
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
