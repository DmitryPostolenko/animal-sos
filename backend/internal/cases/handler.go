package cases

import (
	"crypto/cipher"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Handler serves the inbox until it moves to notifications.
type Handler struct {
	db     *pgxpool.Pool
	auth   func(pgx.Tx) identity.Access
	key    [32]byte
	cursor cipher.AEAD
}

func NewHandler(db *pgxpool.Pool, auth func(pgx.Tx) identity.Access, key [32]byte) (*Handler, error) {
	s := &Handler{db: db, auth: auth, key: key}
	cursor, err := newCaseCursor(s.digest("case-cursor-key-v1", nil))
	if err != nil {
		return nil, err
	}
	s.cursor = cursor
	return s, nil
}
