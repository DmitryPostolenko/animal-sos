package application

import (
	"context"
	"errors"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	ErrBootstrapEmail      = errors.New("an explicit valid owner email is required")
	ErrBootstrapAccount    = errors.New("an active account for the owner email is required")
	ErrBootstrapAlreadyRun = errors.New("staff bootstrap is already complete")
)

func lockStaffRoleChanges(ctx context.Context, tx RoleLockStore) error {
	return tx.LockRoleChanges(ctx)
}

// Bootstrap grants the first global role to an existing active account.
type Bootstrap struct{ Work Work[BootstrapStore] }

func (s Bootstrap) Grant(ctx context.Context, address string) error {
	email, ok := identity.NormalizeEmail(address)
	if !ok {
		return ErrBootstrapEmail
	}
	return s.Work(ctx, func(ctx context.Context, tx BootstrapStore) error {
		if err := lockStaffRoleChanges(ctx, tx); err != nil {
			return err
		}

		alreadyRun, err := tx.CheckBootstrap(ctx)
		if err != nil {
			return err
		}
		if alreadyRun {
			return ErrBootstrapAlreadyRun
		}

		accountID, err := tx.FindOwner(ctx, email)
		if errors.Is(err, value.ErrMissing) {
			return ErrBootstrapAccount
		}
		if err != nil {
			return err
		}

		grantID, err := tx.GrantOwner(ctx, accountID)
		if err != nil {
			return err
		}
		if err := tx.RecordBootstrap(ctx); err != nil {
			return err
		}
		if err := insertAudit(ctx, tx, auditEntry{
			Action: "grant_role", TargetType: "staff_grant", TargetID: grantID, Reason: "Initial administrator bootstrap",
		}); err != nil {
			return err
		}
		return nil
	})
}
