package cases

import (
	"crypto/cipher"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	ReportsEnabled  bool
	TermsVersion    string
	PrivacyVersion  string
	UGCRulesVersion string
	CreateKey       [32]byte
}

// Handler shares authenticated reads and signed cursors across case routes.
type Handler struct {
	db     *pgxpool.Pool
	auth   *identity.Service
	cfg    Config
	cursor cipher.AEAD
}

func NewHandler(db *pgxpool.Pool, auth *identity.Service, cfg Config) (*Handler, error) {
	s := &Handler{db: db, auth: auth, cfg: cfg}
	cursor, err := newCaseCursor(s.digest("case-cursor-key-v1", nil))
	if err != nil {
		return nil, err
	}
	s.cursor = cursor
	return s, nil
}
