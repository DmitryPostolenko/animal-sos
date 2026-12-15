package identity

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffAccountStatus uses the current Staff transaction; the caller owns commit.
func StaffAccountStatus(tx pgx.Tx) contract.AccountStatusWriter {
	return postgres.BindAccountStatus(tx)
}
