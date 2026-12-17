package staff

import (
	"github.com/jackc/pgx/v5"
)

type Store struct{ tx pgx.Tx }

func Bind(tx pgx.Tx) Store { return Store{tx: tx} }
