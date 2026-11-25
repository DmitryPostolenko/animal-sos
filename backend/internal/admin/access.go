package admin

import (
	"context"
	"errors"
	"slices"

	"github.com/gin-gonic/gin"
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
	err := tx.QueryRow(ctx, "SELECT status FROM public.identity_accounts WHERE id = $1 FOR NO KEY UPDATE", accountID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errAuthRequired
	}
	if err != nil {
		return nil, err
	}
	if status != "active" {
		return nil, errAuthRequired
	}
	rows, err := tx.Query(ctx, `
		SELECT role, region_id FROM public.staff_grants
		WHERE account_id = $1 AND revoked_at IS NULL
		ORDER BY role, region_id`, accountID)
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

func (s *Service) registerAccess(routes *gin.RouterGroup) {
	routes.GET("/audit", s.handleAudit)
	routes.POST("/staff/:user_id/roles", s.handleRoleChange("grant_role"))
	routes.DELETE("/staff/:user_id/roles/:role_id", s.handleRoleChange("revoke_role"))
}
