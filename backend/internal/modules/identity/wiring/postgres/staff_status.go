package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffAccountStatus uses the current Staff transaction; the caller owns commit.
func StaffAccountStatus(tx pgx.Tx) contract.AccountModerationTarget {
	return postgres.BindAccountStatus(tx)
}
