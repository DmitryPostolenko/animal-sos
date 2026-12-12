package admin

import (
	"context"
	"errors"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type roleScope struct {
	Role     string      `json:"role"`
	RegionID pgtype.UUID `json:"region_id"`
}

func currentStaff(ctx context.Context, tx pgx.Tx, accountID pgtype.UUID) ([]roleScope, error) {
	// Account state, grant changes, and protected transactions share the
	// account lock. Acquire it before locking any staff session rows.
	var status string
	err := postgres.LockStaffAccount(ctx, tx, accountID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errAuthRequired
	}
	if err != nil {
		return nil, err
	}
	if status != "active" {
		return nil, errAuthRequired
	}
	rows, err := postgres.ActiveRoles(ctx, tx, accountID)
	if err != nil {
		return nil, err
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByPos[roleScope])
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return nil, errAccessDenied
	}
	return roles, nil
}

func hasGlobalStaffRole(roles []roleScope) bool {
	return slices.Contains(roles, roleScope{Role: "admin"})
}
