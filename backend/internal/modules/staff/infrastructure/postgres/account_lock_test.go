package postgres

import (
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/jackc/pgx/v5"
)

type lockAccountTx struct{ pgx.Tx }
type lockedAccountTarget struct {
	identity.AccountModerationTarget
}

func TestAccountModerationBindsIdentityOnTheExistingStaffTransaction(t *testing.T) {
	tx, port := &lockAccountTx{}, &lockedAccountTarget{}
	store := Store{tx: tx, bind: Bindings{AccountStatus: func(bound pgx.Tx) identity.AccountModerationTarget {
		if bound != tx {
			t.Fatal("Identity must receive the current Staff transaction")
		}
		return port
	}}}
	if store.AccountStatus() != port {
		t.Fatal("Staff must use the existing bound Identity port")
	}
}
