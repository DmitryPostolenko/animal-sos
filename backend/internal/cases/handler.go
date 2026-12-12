package cases

import (
	"crypto/cipher"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	LockForMessage func(pgx.Tx) contract.LockForMessage
	ReportsEnabled bool
	CreateKey      [32]byte
}

// Handler serves messages and inbox requests during their migration.
type Handler struct {
	db     *pgxpool.Pool
	auth   func(pgx.Tx) identity.Access
	cfg    Config
	cursor cipher.AEAD
}

func NewHandler(db *pgxpool.Pool, auth func(pgx.Tx) identity.Access, cfg Config) (*Handler, error) {
	s := &Handler{db: db, auth: auth, cfg: cfg}
	cursor, err := newCaseCursor(s.digest("case-cursor-key-v1", nil))
	if err != nil {
		return nil, err
	}
	s.cursor = cursor
	return s, nil
}
