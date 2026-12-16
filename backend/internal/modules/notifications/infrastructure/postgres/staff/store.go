package staff

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/jackc/pgx/v5"
)

type Store struct{ tx pgx.Tx }

func Bind(tx pgx.Tx) contract.Jobs { return Store{tx: tx} }
