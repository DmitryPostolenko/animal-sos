package application

import (
	"context"
	"errors"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func currentStaff(ctx context.Context, tx AccessStore, accountID value.ID) ([]RoleScope, error) {
	// Account state, grant changes, and protected transactions share the
	// account lock. Acquire it before locking any staff session rows.
	status, err := tx.LockStaffAccount(ctx, accountID)
	if errors.Is(err, value.ErrMissing) {
		return nil, errAuthRequired
	}
	if err != nil {
		return nil, err
	}
	if status != "active" {
		return nil, errAuthRequired
	}
	roles, err := tx.ActiveRoles(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return nil, errAccessDenied
	}
	return roles, nil
}

func hasGlobalStaffRole(roles []RoleScope) bool {
	return slices.Contains(roles, RoleScope{Role: "admin"})
}
