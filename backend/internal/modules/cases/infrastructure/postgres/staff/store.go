package staff

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/jackc/pgx/v5"
)

type Store struct{ tx pgx.Tx }

func Bind(tx pgx.Tx) Store { return Store{tx: tx} }

type caseAccess struct {
	Store
	thresholds contract.ResponseThresholds
}

func BindAccess(tx pgx.Tx, thresholds contract.ResponseThresholds) contract.CaseAccess {
	return caseAccess{Store: Bind(tx), thresholds: thresholds}
}
