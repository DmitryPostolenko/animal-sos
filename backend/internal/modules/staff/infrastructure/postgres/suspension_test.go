package postgres

import (
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/jackc/pgx/v5"
)

type suspensionWorkTx struct{ pgx.Tx }
type suspensionWorkPort struct{ cases.SuspensionCoordination }

func TestSuspensionBindsOnTheExistingStaffWorkTransaction(t *testing.T) {
	tx, port := &suspensionWorkTx{}, &suspensionWorkPort{}
	s := Store{tx: tx, bind: Bindings{Suspension: func(supplied pgx.Tx) cases.SuspensionCoordination {
		if supplied != tx {
			t.Fatal("Rescue did not receive the existing Staff write transaction")
		}
		return port
	}}}
	if got := s.Suspension(); got != port {
		t.Fatal("the caller must use the bound Rescue port")
	}
}
